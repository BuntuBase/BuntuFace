//! ArcFace (arXiv:1801.07698): softmax dengan margin sudut.

use buntuface_model::l2_normalize;
use burn::module::{Module, Param};
use burn::nn::Initializer;
use burn::tensor::activation::log_softmax;
use burn::tensor::{Device, Int, Tensor};

#[derive(Module, Debug)]
pub struct ArcFace {
    /// Satu vektor pusat per identitas, bentuk [kelas, dimensi].
    weight: Param<Tensor<2>>,
}

impl ArcFace {
    pub fn new(classes: usize, dim: usize, device: &Device) -> Self {
        let weight = Initializer::Normal {
            mean: 0.0,
            std: 0.01,
        }
        .init([classes, dim], device);
        Self { weight }
    }

    /// Cross-entropy rata-rata. `embedding` belum perlu dinormalisasi.
    pub fn loss(
        &self,
        embedding: Tensor<2>,
        labels: Tensor<1, Int>,
        scale: f64,
        margin: f64,
    ) -> Tensor<1> {
        let [batch, _] = embedding.dims();
        let [classes, _] = self.weight.dims();
        let cosine = l2_normalize(embedding)
            .matmul(l2_normalize(self.weight.val()).transpose())
            .clamp(-1.0 + 1e-7, 1.0 - 1e-7);
        let index = labels.reshape([batch, 1]);
        let target = cosine.clone().gather(1, index.clone());

        // cos(theta + m) = cos(theta) cos(m) - sin(theta) sin(m)
        let sine = (target.clone().powi_scalar(2).neg().add_scalar(1.0))
            .clamp(1e-7, 1.0)
            .sqrt();
        let phi = target.clone().mul_scalar(margin.cos()) - sine.mul_scalar(margin.sin());
        // Jika theta + m > pi, pakai penalti linear supaya tetap monoton.
        let fallback = target.clone().sub_scalar(margin.sin() * margin);
        let valid = target
            .clone()
            .greater_elem((std::f64::consts::PI - margin).cos());
        let phi = fallback.mask_where(valid, phi);

        let one_hot: Tensor<2> = {
            let index_1d: Tensor<1, Int> = index.clone().reshape([batch]);
            index_1d.one_hot::<2>(classes).float()
        };
        let logits = (cosine + one_hot * (phi - target)).mul_scalar(scale);
        log_softmax(logits, 1).gather(1, index).mean().neg()
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn margin_matches_formula() {
        let device = Device::flex();
        let head = ArcFace {
            weight: Param::from_tensor(Tensor::from_floats([[1.0, 0.0], [0.0, 1.0]], &device)),
        };
        let x = Tensor::<2>::from_floats([[0.6, 0.8]], &device);
        let y = Tensor::<1, Int>::from_ints([0], &device);
        let (s, m) = (4.0f64, 0.5f64);
        let loss: f32 = head.loss(x, y, s, m).into_scalar();
        let a = s * ((0.6f64).acos() + m).cos();
        let b = s * 0.8;
        let expected = -(a - (a.exp() + b.exp()).ln());
        assert!(
            (loss as f64 - expected).abs() < 1e-4,
            "{loss} != {expected}"
        );
    }
}
