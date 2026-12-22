//! Sumber data: LMDB (format HSFace) atau folder `root/<identitas>/<foto>`.

use anyhow::{bail, ensure, Context, Result};
use heed::types::Bytes;
use heed::{Database, Env, EnvFlags, EnvOpenOptions};
use image::imageops::FilterType;
use rayon::prelude::*;
use std::collections::BTreeMap;
use std::path::{Path, PathBuf};

pub const SIZE: usize = buntuface_model::INPUT_SIZE;

enum Location {
    Lmdb(Vec<u8>),
    File(PathBuf),
}

struct Sample {
    location: Location,
    label: usize,
}

pub struct Dataset {
    env: Option<(Env, Database<Bytes, Bytes>)>,
    samples: Vec<Sample>,
    pub classes: usize,
}

fn open_lmdb(path: &Path) -> Result<(Env, Database<Bytes, Bytes>)> {
    let mut options = EnvOpenOptions::new();
    options.map_size(64 << 30);
    let mut flags = EnvFlags::READ_ONLY | EnvFlags::NO_LOCK;
    if path.is_file() {
        flags |= EnvFlags::NO_SUB_DIR;
    }
    // SAFETY: file dibuka hanya-baca dan tidak diubah proses lain selama training.
    let env = unsafe {
        options.flags(flags);
        options.open(path)?
    };
    let txn = env.read_txn()?;
    let db = env
        .open_database(&txn, None)?
        .context("LMDB tidak punya database utama")?;
    txn.commit()?;
    Ok((env, db))
}

/// Record HSFace/insightface umumnya msgpack `(gambar, label)`. Format ini belum
/// dicek terhadap file asli, jadi pencarian gambar dan label dibuat longgar.
fn parse_record(bytes: &[u8]) -> Result<(Vec<u8>, i64)> {
    fn walk(value: &rmpv::Value, image: &mut Option<Vec<u8>>, label: &mut Option<i64>) {
        use rmpv::Value;
        match value {
            Value::Binary(b) if image.is_none() && is_image(b) => *image = Some(b.clone()),
            Value::Integer(i) if label.is_none() => *label = i.as_i64(),
            Value::F32(f) if label.is_none() => *label = Some(*f as i64),
            Value::F64(f) if label.is_none() => *label = Some(*f as i64),
            Value::Array(items) => items.iter().for_each(|v| walk(v, image, label)),
            Value::Map(items) => items.iter().for_each(|(_, v)| walk(v, image, label)),
            _ => {}
        }
    }
    let value = rmpv::decode::read_value(&mut &bytes[..]).context("record bukan msgpack")?;
    let (mut image, mut label) = (None, None);
    walk(&value, &mut image, &mut label);
    Ok((
        image.context("record tanpa gambar JPEG/PNG")?,
        label.context("record tanpa label")?,
    ))
}

fn is_image(b: &[u8]) -> bool {
    b.starts_with(&[0xFF, 0xD8]) || b.starts_with(b"\x89PNG")
}

/// Cetak beberapa record pertama untuk memastikan format file.
pub fn inspect(path: &Path) -> Result<()> {
    let (env, db) = open_lmdb(path)?;
    let txn = env.read_txn()?;
    println!("jumlah entri: {}", db.len(&txn)?);
    for entry in db.iter(&txn)?.take(5) {
        let (key, value) = entry?;
        let head = &value[..value.len().min(32)];
        println!(
            "key={:?} ukuran={} awal={head:02x?}",
            String::from_utf8_lossy(key),
            value.len()
        );
        match parse_record(value) {
            Ok((image, label)) => println!("  -> gambar {} byte, label {label}", image.len()),
            Err(e) => println!("  -> gagal dibaca: {e:#}"),
        }
    }
    Ok(())
}

impl Dataset {
    pub fn open(path: &Path) -> Result<Self> {
        let is_lmdb = path.is_file() || path.join("data.mdb").exists();
        let (env, mut raw) = if is_lmdb {
            let (env, db) = open_lmdb(path)?;
            let mut raw = Vec::new();
            {
                let txn = env.read_txn()?;
                for entry in db.iter(&txn)? {
                    let (key, value) = entry?;
                    if key.starts_with(b"__") {
                        continue;
                    }
                    let (_, label) = parse_record(value)
                        .with_context(|| format!("key {:?}", String::from_utf8_lossy(key)))?;
                    raw.push((label, Location::Lmdb(key.to_vec())));
                }
            }
            (Some((env, db)), raw)
        } else {
            (None, scan_folder(path)?)
        };
        ensure!(!raw.is_empty(), "dataset kosong: {}", path.display());

        // Label dipetakan ke 0..classes. Urutan sampel dibuat deterministik.
        raw.sort_by_key(|(label, _)| *label);
        let mut ids = BTreeMap::new();
        let samples = raw
            .into_iter()
            .map(|(label, location)| {
                let next = ids.len();
                let label = *ids.entry(label).or_insert(next);
                Sample { location, label }
            })
            .collect();
        Ok(Self {
            env,
            samples,
            classes: ids.len(),
        })
    }

    pub fn len(&self) -> usize {
        self.samples.len()
    }

    pub fn label(&self, index: usize) -> usize {
        self.samples[index].label
    }

    /// Decode satu batch menjadi piksel CHW ternormalisasi.
    pub fn load(&self, indices: &[usize], flips: &[bool]) -> Result<Vec<f32>> {
        let mut encoded = Vec::with_capacity(indices.len());
        let txn = match &self.env {
            Some((env, _)) => Some(env.read_txn()?),
            None => None,
        };
        for &i in indices {
            encoded.push(match &self.samples[i].location {
                Location::Lmdb(key) => {
                    let (_, db) = self.env.as_ref().context("LMDB tertutup")?;
                    let value = db
                        .get(txn.as_ref().context("tanpa transaksi")?, key)?
                        .context("key hilang")?;
                    parse_record(value)?.0
                }
                Location::File(path) => std::fs::read(path)?,
            });
        }
        let mut pixels = vec![0f32; indices.len() * 3 * SIZE * SIZE];
        pixels
            .par_chunks_mut(3 * SIZE * SIZE)
            .zip(encoded.par_iter().zip(flips.par_iter()))
            .try_for_each(|(out, (bytes, &flip))| decode_into(bytes, flip, out))?;
        Ok(pixels)
    }
}

fn decode_into(bytes: &[u8], flip: bool, out: &mut [f32]) -> Result<()> {
    let mut image = image::load_from_memory(bytes)?.to_rgb8();
    if image.dimensions() != (SIZE as u32, SIZE as u32) {
        image = image::imageops::resize(&image, SIZE as u32, SIZE as u32, FilterType::Triangle);
    }
    for (x, y, pixel) in image.enumerate_pixels() {
        let x = if flip {
            SIZE - 1 - x as usize
        } else {
            x as usize
        };
        for c in 0..3 {
            out[c * SIZE * SIZE + y as usize * SIZE + x] = (pixel[c] as f32 - 127.5) / 128.0;
        }
    }
    Ok(())
}

fn scan_folder(root: &Path) -> Result<Vec<(i64, Location)>> {
    if !root.is_dir() {
        bail!("tidak ditemukan: {}", root.display());
    }
    let mut people: Vec<PathBuf> = std::fs::read_dir(root)?
        .map(|e| Ok(e?.path()))
        .collect::<Result<_>>()?;
    people.retain(|p| p.is_dir());
    people.sort();
    let mut out = Vec::new();
    for (label, person) in people.iter().enumerate() {
        let mut files: Vec<PathBuf> = std::fs::read_dir(person)?
            .map(|e| Ok(e?.path()))
            .collect::<Result<_>>()?;
        files.sort();
        for file in files {
            let ext = file
                .extension()
                .and_then(|e| e.to_str())
                .unwrap_or("")
                .to_lowercase();
            if matches!(ext.as_str(), "jpg" | "jpeg" | "png") {
                out.push((label as i64, Location::File(file)));
            }
        }
    }
    Ok(out)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn reads_msgpack_record_from_lmdb() -> Result<()> {
        let dir = std::env::temp_dir().join(format!("bf-lmdb-{}", std::process::id()));
        std::fs::create_dir_all(&dir)?;
        let mut jpeg = Vec::new();
        image::RgbImage::from_pixel(112, 112, image::Rgb([200, 10, 10])).write_to(
            &mut std::io::Cursor::new(&mut jpeg),
            image::ImageFormat::Jpeg,
        )?;
        {
            // SAFETY: direktori sementara milik test ini saja.
            let env = unsafe { EnvOpenOptions::new().map_size(1 << 24).open(&dir)? };
            let mut txn = env.write_txn()?;
            let db: Database<Bytes, Bytes> = env.create_database(&mut txn, None)?;
            for (i, label) in [7i64, 7, 9].iter().enumerate() {
                let value = rmpv::Value::Array(vec![
                    rmpv::Value::Binary(jpeg.clone()),
                    rmpv::Value::from(*label),
                ]);
                let mut bytes = Vec::new();
                rmpv::encode::write_value(&mut bytes, &value)?;
                db.put(&mut txn, i.to_string().as_bytes(), &bytes)?;
            }
            db.put(&mut txn, b"__len__", &[3])?;
            txn.commit()?;
            env.prepare_for_closing().wait();
        }
        let data = Dataset::open(&dir)?;
        assert_eq!((data.len(), data.classes), (3, 2));
        let pixels = data.load(&[0, 2], &[false, true])?;
        assert!(pixels[0] > 0.4 && pixels[SIZE * SIZE] < -0.8);
        std::fs::remove_dir_all(&dir)?;
        Ok(())
    }
}
