//! Akurasi verifikasi pada identitas yang tidak ikut dilatih.

use crate::data::Dataset;
use crate::images_tensor;
use anyhow::Result;
use buntuface_model::{l2_normalize, MobileFaceNet, EMBEDDING_DIM};
use burn::module::Module;
use burn::tensor::Device;

const PER_PERSON: usize = 10;

pub struct Pairs {
    images: Vec<usize>,
    /// (indeks a, indeks b, orang yang sama) terhadap `images`.
    pairs: Vec<(usize, usize, bool)>,
}

impl Pairs {
    pub fn build(data: &Dataset, holdout: usize) -> Option<Self> {
        let first = data.classes - holdout;
        let mut people = vec![Vec::new(); holdout];
        let mut images = Vec::new();
        for i in 0..data.len() {
            let label = data.label(i);
            if label >= first && people[label - first].len() < PER_PERSON {
                people[label - first].push(images.len());
                images.push(i);
            }
        }
        people.retain(|p| !p.is_empty());
        let mut pairs = Vec::new();
        for (n, person) in people.iter().enumerate() {
            for k in 1..person.len() {
                let other = &people[(n + k) % people.len()];
                if people.len() < 2 || n == (n + k) % people.len() {
                    continue;
                }
                pairs.push((person[0], person[k], true));
                pairs.push((person[0], other[k % other.len()], false));
            }
        }
        (!pairs.is_empty()).then_some(Self { images, pairs })
    }

    /// Akurasi pada ambang cosine terbaik (sedikit optimistis).
    pub fn accuracy(&self, data: &Dataset, model: &MobileFaceNet) -> Result<f64> {
        let device: Device = model.devices()[0].clone();
        let mut embeddings: Vec<f32> = Vec::with_capacity(self.images.len() * EMBEDDING_DIM);
        for chunk in self.images.chunks(128) {
            let pixels = data.load(chunk, &vec![false; chunk.len()])?;
            let out = l2_normalize(model.forward(images_tensor(pixels, chunk.len(), &device)));
            embeddings.extend(out.into_data().iter::<f32>());
        }
        let row = |i: usize| &embeddings[i * EMBEDDING_DIM..(i + 1) * EMBEDDING_DIM];
        let scores: Vec<(f32, bool)> = self
            .pairs
            .iter()
            .map(|&(a, b, same)| (row(a).iter().zip(row(b)).map(|(x, y)| x * y).sum(), same))
            .collect();
        Ok(best_accuracy(scores))
    }
}

/// Akurasi tertinggi dari semua ambang "sama jika skor >= ambang".
fn best_accuracy(mut scores: Vec<(f32, bool)>) -> f64 {
    scores.sort_by(|a, b| b.0.total_cmp(&a.0));
    let total = scores.len();
    // Ambang di atas semua skor: semua pasangan dianggap berbeda.
    let mut correct = scores.iter().filter(|s| !s.1).count();
    let mut best = correct;
    for (i, &(score, same)) in scores.iter().enumerate() {
        if same {
            correct += 1;
        } else {
            correct -= 1;
        }
        if scores.get(i + 1).is_none_or(|next| next.0 != score) {
            best = best.max(correct);
        }
    }
    best as f64 / total as f64
}

#[cfg(test)]
mod tests {
    #[test]
    fn threshold_search() {
        let separable = vec![(0.9, true), (0.8, true), (0.2, false), (0.1, false)];
        assert_eq!(super::best_accuracy(separable), 1.0);
        let tied = vec![(0.5, true), (0.5, false)];
        assert_eq!(super::best_accuracy(tied), 0.5);
    }
}
