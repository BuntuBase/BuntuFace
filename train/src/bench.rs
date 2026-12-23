//! Pengukuran kecepatan, dipecah per step dan per jenis operasi untuk mencari bottleneck.

use crate::arcface::ArcFace;
use crate::data::SIZE;
use crate::{images_tensor, optimizer};
use anyhow::Result;
use buntuface_model::{MobileFaceNet, EMBEDDING_DIM};
use burn::nn::conv::{Conv2d, Conv2dConfig};
use burn::nn::PaddingConfig2d;
use burn::optim::GradientsParams;
use burn::tensor::{Device, Int, Tensor, TensorData};
use rand::Rng;
use std::time::Instant;

fn millis(clock: Instant) -> f64 {
    clock.elapsed().as_secs_f64() * 1000.0
}

/// Ukur step training penuh. Waktu tiap step dicetak supaya pemanasan
/// (kompilasi kernel dan autotune) terlihat terpisah dari kecepatan tetap.
pub fn steps(device: Device, batch: usize, steps: usize, classes: usize) -> Result<()> {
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

    println!("step | forward ms | backward ms | optimizer ms");
    let mut steady = Vec::new();
    for step in 0..steps {
        let images = images_tensor(pixels.clone(), batch, &device);
        let target: Tensor<1, Int> =
            Tensor::from_data(TensorData::new(labels.clone(), [batch]), &device);
        device.sync()?;

        let clock = Instant::now();
        let loss = head.loss(model.forward(images), target, 64.0, 0.5);
        device.sync()?;
        let forward = millis(clock);

        let clock = Instant::now();
        let mut grads = loss.backward();
        device.sync()?;
        let backward = millis(clock);

        let clock = Instant::now();
        let model_grads = GradientsParams::from_module(&mut grads, &model);
        let head_grads = GradientsParams::from_module(&mut grads, &head);
        model = model_optim.step(0.01, model, model_grads);
        head = head_optim.step(0.01, head, head_grads);
        device.sync()?;
        let update = millis(clock);

        println!("{step:4} | {forward:10.0} | {backward:11.0} | {update:12.0}");
        // Separuh pertama dianggap pemanasan.
        if step >= steps / 2 {
            steady.push(forward + backward + update);
        }
    }
    let average = steady.iter().sum::<f64>() / steady.len().max(1) as f64;
    let speed = batch as f64 * 1000.0 / average;
    println!(
        "setelah pemanasan: {speed:.1} foto/dtk; 468.603 foto x 26 epoch = {:.1} jam",
        468_603.0 * 26.0 / speed / 3600.0
    );
    Ok(())
}

/// Ukur forward + backward tiap jenis operasi di MobileFaceNet secara terpisah.
pub fn ops(device: Device, batch: usize) -> Result<()> {
    let device = device.autodiff();
    let conv = |input: usize, output: usize, kernel: usize, padding: usize, groups: usize| {
        Conv2dConfig::new([input, output], [kernel, kernel])
            .with_padding(PaddingConfig2d::Explicit(
                padding, padding, padding, padding,
            ))
            .with_groups(groups)
            .with_bias(false)
            .init(&device)
    };
    let cases: [(&str, Conv2d, [usize; 4]); 4] = [
        (
            "conv 1x1 128->256",
            conv(128, 256, 1, 0, 1),
            [batch, 128, 14, 14],
        ),
        (
            "conv 3x3 biasa 128",
            conv(128, 128, 3, 1, 1),
            [batch, 128, 14, 14],
        ),
        (
            "depthwise 3x3 256",
            conv(256, 256, 3, 1, 256),
            [batch, 256, 14, 14],
        ),
        (
            "depthwise 7x7 512",
            conv(512, 512, 7, 0, 512),
            [batch, 512, 7, 7],
        ),
    ];
    println!("operasi (forward + backward), batch {batch}");
    for (name, layer, shape) in &cases {
        let ms = average_ms(&device, || {
            let x = Tensor::<4>::ones(*shape, &device).require_grad();
            layer.forward(x).sum().backward();
        })?;
        println!("  {name:20} {ms:8.1} ms");
    }
    let head = ArcFace::new(10_000, EMBEDDING_DIM, &device);
    let labels: Tensor<1, Int> = Tensor::zeros([batch], &device);
    let ms = average_ms(&device, || {
        let x = Tensor::<2>::ones([batch, EMBEDDING_DIM], &device).require_grad();
        head.loss(x, labels.clone(), 64.0, 0.5).backward();
    })?;
    println!("  {:20} {ms:8.1} ms", "ArcFace 10.000 kelas");
    Ok(())
}

/// Rata-rata 10 putaran setelah 5 putaran pemanasan.
fn average_ms(device: &Device, mut run: impl FnMut()) -> Result<f64> {
    for _ in 0..5 {
        run();
        device.sync()?;
    }
    let clock = Instant::now();
    for _ in 0..10 {
        run();
        device.sync()?;
    }
    Ok(millis(clock) / 10.0)
}
