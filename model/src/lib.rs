//! MobileFaceNet (arXiv:1804.07573), diinisialisasi acak. Tidak memakai bobot pihak lain.
//! Input [N, 3, 112, 112] RGB dinormalisasi (x - 127.5) / 128. Output embedding 128 dimensi.

use burn::module::Module;
use burn::nn::conv::{Conv2d, Conv2dConfig};
use burn::nn::{BatchNorm, BatchNormConfig, PRelu, PReluConfig, PaddingConfig2d};
use burn::tensor::{Device, Tensor};

pub const INPUT_SIZE: usize = 112;
pub const EMBEDDING_DIM: usize = 128;

/// Convolution + batch norm, dengan PReLU opsional.
#[derive(Module, Debug)]
pub struct ConvBlock {
    conv: Conv2d,
    norm: BatchNorm,
    act: Option<PRelu>,
}

impl ConvBlock {
    #[allow(clippy::too_many_arguments)]
    fn new(
        input: usize,
        output: usize,
        kernel: usize,
        stride: usize,
        padding: usize,
        groups: usize,
        activation: bool,
        device: &Device,
    ) -> Self {
        Self {
            conv: Conv2dConfig::new([input, output], [kernel, kernel])
                .with_stride([stride, stride])
                .with_padding(PaddingConfig2d::Explicit(
                    padding, padding, padding, padding,
                ))
                .with_groups(groups)
                .with_bias(false)
                .init(device),
            norm: BatchNormConfig::new(output).init(device),
            act: activation.then(|| PReluConfig::new().with_num_parameters(output).init(device)),
        }
    }

    fn forward(&self, x: Tensor<4>) -> Tensor<4> {
        let x = self.norm.forward(self.conv.forward(x));
        match &self.act {
            Some(act) => act.forward(x),
            None => x,
        }
    }
}

/// Inverted residual bottleneck.
#[derive(Module, Debug)]
pub struct Bottleneck {
    expand: ConvBlock,
    depthwise: ConvBlock,
    project: ConvBlock,
    residual: bool,
}

impl Bottleneck {
    fn new(input: usize, output: usize, expansion: usize, stride: usize, device: &Device) -> Self {
        let hidden = input * expansion;
        Self {
            expand: ConvBlock::new(input, hidden, 1, 1, 0, 1, true, device),
            depthwise: ConvBlock::new(hidden, hidden, 3, stride, 1, hidden, true, device),
            project: ConvBlock::new(hidden, output, 1, 1, 0, 1, false, device),
            residual: stride == 1 && input == output,
        }
    }

    fn forward(&self, x: Tensor<4>) -> Tensor<4> {
        if self.residual {
            let y = self
                .project
                .forward(self.depthwise.forward(self.expand.forward(x.clone())));
            x + y
        } else {
            self.project
                .forward(self.depthwise.forward(self.expand.forward(x)))
        }
    }
}

#[derive(Module, Debug)]
pub struct MobileFaceNet {
    stem: ConvBlock,
    stem_depthwise: ConvBlock,
    blocks: Vec<Bottleneck>,
    head: ConvBlock,
    global_depthwise: ConvBlock,
    embedding: ConvBlock,
}

impl MobileFaceNet {
    pub fn new(device: &Device) -> Self {
        // (expansion, channel, ulang, stride blok pertama)
        let stages = [
            (2, 64, 5, 2),
            (4, 128, 1, 2),
            (2, 128, 6, 1),
            (4, 128, 1, 2),
            (2, 128, 2, 1),
        ];
        let mut blocks = Vec::new();
        let mut channels = 64;
        for (expansion, output, repeat, stride) in stages {
            for i in 0..repeat {
                let stride = if i == 0 { stride } else { 1 };
                blocks.push(Bottleneck::new(channels, output, expansion, stride, device));
                channels = output;
            }
        }
        Self {
            stem: ConvBlock::new(3, 64, 3, 2, 1, 1, true, device),
            stem_depthwise: ConvBlock::new(64, 64, 3, 1, 1, 64, true, device),
            blocks,
            head: ConvBlock::new(128, 512, 1, 1, 0, 1, true, device),
            global_depthwise: ConvBlock::new(512, 512, 7, 1, 0, 512, false, device),
            embedding: ConvBlock::new(512, EMBEDDING_DIM, 1, 1, 0, 1, false, device),
        }
    }

    /// Embedding mentah (belum dinormalisasi L2), bentuk [N, 128].
    pub fn forward(&self, x: Tensor<4>) -> Tensor<2> {
        let mut x = self.stem_depthwise.forward(self.stem.forward(x));
        for block in &self.blocks {
            x = block.forward(x);
        }
        let x = self.global_depthwise.forward(self.head.forward(x));
        self.embedding.forward(x).flatten(1, 3)
    }
}

/// Normalisasi L2 per baris.
pub fn l2_normalize(x: Tensor<2>) -> Tensor<2> {
    let norm = x.clone().powi_scalar(2).sum_dim(1).add_scalar(1e-10).sqrt();
    x / norm
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn output_shape_and_size() {
        let device = Device::flex();
        let model = MobileFaceNet::new(&device);
        let x = Tensor::<4>::zeros([2, 3, INPUT_SIZE, INPUT_SIZE], &device);
        assert_eq!(model.forward(x).dims(), [2, EMBEDDING_DIM]);
        let params = model.num_params();
        println!("parameter: {params}");
        assert!((900_000..1_200_000).contains(&params));
    }
}
