mod arcface;
mod data;
mod eval;

use anyhow::{ensure, Context, Result};
use arcface::ArcFace;
use buntuface_model::{MobileFaceNet, EMBEDDING_DIM};
use burn::module::Module;
use burn::optim::decay::WeightDecayConfig;
use burn::optim::momentum::MomentumConfig;
use burn::optim::{GradientsParams, SgdConfig};
use burn::store::ModuleRecord;
use burn::tensor::{Device, Int, Tensor, TensorData};
use clap::{Args, Parser, Subcommand, ValueEnum};
use data::{Dataset, SIZE};
use rand::seq::SliceRandom;
use rand::Rng;
use std::path::PathBuf;
use std::sync::mpsc::sync_channel;
use std::time::Instant;

#[derive(Parser)]
struct Cli {
    /// Perangkat komputasi (tergantung feature saat build).
    #[arg(long, value_enum, global = true, default_value = DEFAULT_DEVICE)]
    device: DeviceKind,
    #[command(subcommand)]
    command: Command,
}

#[derive(Clone, Copy, ValueEnum)]
enum DeviceKind {
    #[cfg(feature = "cpu")]
    Cpu,
    #[cfg(feature = "libtorch")]
    Libtorch,
    #[cfg(feature = "libtorch")]
    LibtorchCuda,
    #[cfg(feature = "cuda")]
    Cuda,
}

#[cfg(feature = "cpu")]
const DEFAULT_DEVICE: &str = "cpu";
#[cfg(all(not(feature = "cpu"), feature = "libtorch"))]
const DEFAULT_DEVICE: &str = "libtorch-cuda";
#[cfg(all(not(feature = "cpu"), not(feature = "libtorch")))]
const DEFAULT_DEVICE: &str = "cuda";

impl DeviceKind {
    fn device(self) -> Device {
        match self {
            #[cfg(feature = "cpu")]
            Self::Cpu => Device::flex(),
            #[cfg(feature = "libtorch")]
            Self::Libtorch => Device::libtorch(),
            #[cfg(feature = "libtorch")]
            Self::LibtorchCuda => Device::libtorch_cuda(0),
            #[cfg(feature = "cuda")]
            Self::Cuda => Device::cuda(0),
        }
    }
}

#[derive(Subcommand)]
enum Command {
    /// Latih model dari nol.
    Train(TrainArgs),
    /// Cetak beberapa record LMDB untuk memastikan formatnya.
    Inspect { data: PathBuf },
    /// Ukur kecepatan training dengan data acak.
    Bench {
        #[arg(long, default_value_t = 128)]
        batch: usize,
        #[arg(long, default_value_t = 20)]
        steps: usize,
        #[arg(long, default_value_t = 10_000)]
        classes: usize,
    },
}

#[derive(Args)]
struct TrainArgs {
    /// File LMDB atau folder `<identitas>/<foto>`.
    #[arg(long)]
    data: PathBuf,
    #[arg(long, default_value = "runs/default")]
    out: PathBuf,
    #[arg(long, default_value_t = 26)]
    epochs: usize,
    #[arg(long, default_value_t = 256)]
    batch: usize,
    #[arg(long, default_value_t = 0.1)]
    lr: f64,
    #[arg(long, default_value_t = 0.5)]
    margin: f64,
    #[arg(long, default_value_t = 64.0)]
    scale: f64,
    /// Jumlah identitas terakhir yang tidak dilatih, dipakai untuk menguji akurasi.
    #[arg(long, default_value_t = 200)]
    holdout: usize,
    /// Batasi jumlah identitas training (uji coba cepat).
    #[arg(long)]
    max_identities: Option<usize>,
    /// Lanjutkan dari checkpoint di folder --out.
    #[arg(long)]
    resume: bool,
}

fn main() -> Result<()> {
    let cli = Cli::parse();
    match cli.command {
        Command::Train(args) => train(args, cli.device.device()),
        Command::Inspect { data } => data::inspect(&data),
        Command::Bench {
            batch,
            steps,
            classes,
        } => bench(cli.device.device(), batch, steps, classes),
    }
}

/// Learning rate: warmup 1 epoch, lalu turun 10x pada 60%, 80%, dan 90% epoch.
fn learning_rate(base: f64, step: usize, per_epoch: usize, epochs: usize) -> f64 {
    if step < per_epoch {
        return base * (step + 1) as f64 / per_epoch as f64;
    }
    let progress = (step / per_epoch) as f64 / epochs as f64;
    let drops = [0.6, 0.8, 0.9].iter().filter(|&&p| progress >= p).count();
    base * 0.1f64.powi(drops as i32)
}

fn images_tensor(pixels: Vec<f32>, n: usize, device: &Device) -> Tensor<4> {
    Tensor::from_data(TensorData::new(pixels, [n, 3, SIZE, SIZE]), device)
}

fn optimizer() -> SgdConfig {
    SgdConfig::new()
        .with_momentum(Some(MomentumConfig::new().with_momentum(0.9)))
        .with_weight_decay(Some(WeightDecayConfig::new(5e-4)))
}

fn train(args: TrainArgs, device: Device) -> Result<()> {
    let data = Dataset::open(&args.data)?;
    ensure!(
        data.classes >= args.holdout + 2,
        "identitas hanya {}, kurangi --holdout",
        data.classes
    );
    let classes = (data.classes - args.holdout).min(args.max_identities.unwrap_or(usize::MAX));
    ensure!(classes >= 2, "butuh minimal 2 identitas untuk training");
    let mut indices: Vec<usize> = (0..data.len())
        .filter(|&i| data.label(i) < classes)
        .collect();
    let batch = args.batch.min(indices.len());
    let per_epoch = indices.len() / batch;
    println!(
        "{} foto, {classes} identitas, {per_epoch} step per epoch, {} identitas untuk uji",
        indices.len(),
        args.holdout
    );
    let pairs = eval::Pairs::build(&data, args.holdout);

    let train_device = device.clone().autodiff();
    let mut model = MobileFaceNet::new(&train_device);
    let mut head = ArcFace::new(classes, EMBEDDING_DIM, &train_device);
    std::fs::create_dir_all(&args.out)?;
    let model_path = args.out.join("model.bpk");
    let head_path = args.out.join("head.bpk");
    let epoch_path = args.out.join("epoch.txt");
    let mut start = 0;
    if args.resume {
        start = std::fs::read_to_string(&epoch_path)
            .context("tidak ada checkpoint untuk --resume")?
            .trim()
            .parse()?;
        model = model.load_record(ModuleRecord::load(&model_path)?);
        head = head.load_record(ModuleRecord::load(&head_path)?);
        println!("lanjut dari epoch {start}");
    }
    let config = optimizer();
    let mut model_optim = config.init();
    let mut head_optim = config.init();
    let mut rng = rand::rng();

    for epoch in start..args.epochs {
        indices.shuffle(&mut rng);
        let flips: Vec<bool> = (0..per_epoch * batch).map(|_| rng.random()).collect();
        let clock = Instant::now();
        let mut total = 0.0;

        std::thread::scope(|scope| -> Result<()> {
            // Decode di thread terpisah supaya GPU tidak menunggu.
            let (sender, receiver) = sync_channel(4);
            let (data, indices, flips) = (&data, &indices, &flips);
            scope.spawn(move || {
                for (chunk, flips) in indices.chunks_exact(batch).zip(flips.chunks_exact(batch)) {
                    let labels: Vec<i64> = chunk.iter().map(|&i| data.label(i) as i64).collect();
                    let item = data.load(chunk, flips).map(|pixels| (pixels, labels));
                    if sender.send(item).is_err() {
                        return;
                    }
                }
            });
            for (step, item) in receiver.iter().enumerate() {
                let (pixels, labels) = item?;
                let global = epoch * per_epoch + step;
                let lr = learning_rate(args.lr, global, per_epoch, args.epochs);
                // Margin dinaikkan bertahap selama 2 epoch agar tidak divergen di awal.
                let margin = args.margin * (global as f64 / (2 * per_epoch) as f64).min(1.0);

                let images = images_tensor(pixels, batch, &train_device);
                let labels: Tensor<1, Int> =
                    Tensor::from_data(TensorData::new(labels, [batch]), &train_device);
                let loss = head.loss(model.forward(images), labels, args.scale, margin);
                let value: f32 = loss.clone().into_scalar();
                ensure!(
                    value.is_finite(),
                    "loss tidak valid di step {step}; turunkan --lr"
                );
                total += value as f64;

                let mut grads = loss.backward();
                let model_grads = GradientsParams::from_module(&mut grads, &model);
                let head_grads = GradientsParams::from_module(&mut grads, &head);
                model = model_optim.step(lr, model.clone(), model_grads);
                head = head_optim.step(lr, head.clone(), head_grads);

                if step % 50 == 0 {
                    let speed = ((step + 1) * batch) as f64 / clock.elapsed().as_secs_f64();
                    println!(
                        "epoch {} step {step}/{per_epoch} loss {value:.3} lr {lr:.4} {speed:.0} foto/dtk",
                        epoch + 1
                    );
                }
            }
            Ok(())
        })?;

        model.clone().into_record().save(&model_path)?;
        head.clone().into_record().save(&head_path)?;
        std::fs::write(&epoch_path, (epoch + 1).to_string())?;
        print!(
            "epoch {}/{} selesai: loss {:.3}, {:.0} dtk",
            epoch + 1,
            args.epochs,
            total / per_epoch as f64,
            clock.elapsed().as_secs_f64()
        );
        match &pairs {
            Some(pairs) => println!(
                ", akurasi uji {:.2}%",
                pairs.accuracy(&data, &model.valid())? * 100.0
            ),
            None => println!(),
        }
    }
    Ok(())
}

fn bench(device: Device, batch: usize, steps: usize, classes: usize) -> Result<()> {
    let device = device.autodiff();
    let mut model = MobileFaceNet::new(&device);
    let mut head = ArcFace::new(classes, EMBEDDING_DIM, &device);
    let config = optimizer();
    let (mut model_optim, mut head_optim) = (config.init(), config.init());
    let mut rng = rand::rng();
    let pixels: Vec<f32> = (0..batch * 3 * SIZE * SIZE)
        .map(|_| rng.random_range(-1.0..1.0))
        .collect();
    let labels: Vec<i64> = (0..batch)
        .map(|_| rng.random_range(0..classes) as i64)
        .collect();
    let mut clock = Instant::now();
    // Dua step pertama adalah pemanasan dan tidak dihitung.
    for step in 0..steps + 2 {
        if step == 2 {
            clock = Instant::now();
        }
        let images = images_tensor(pixels.clone(), batch, &device);
        let labels: Tensor<1, Int> =
            Tensor::from_data(TensorData::new(labels.clone(), [batch]), &device);
        let loss = head.loss(model.forward(images), labels, 64.0, 0.5);
        let mut grads = loss.clone().backward();
        let model_grads = GradientsParams::from_module(&mut grads, &model);
        let head_grads = GradientsParams::from_module(&mut grads, &head);
        model = model_optim.step(0.01, model, model_grads);
        head = head_optim.step(0.01, head, head_grads);
        // Membaca loss memaksa antrean GPU selesai.
        let _: f32 = loss.into_scalar();
    }
    let speed = (steps * batch) as f64 / clock.elapsed().as_secs_f64();
    println!(
        "{speed:.1} foto/dtk; 500.000 foto x 26 epoch = {:.1} jam",
        13_000_000.0 / speed / 3600.0
    );
    Ok(())
}
