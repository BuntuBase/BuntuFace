"""Training model pengenalan wajah. Perintah: bench, train, export."""

import argparse
import os
import time
from pathlib import Path

import numpy as np
import torch
import torch.nn.functional as F

from data import Faces, normalize, scan
from model import ArcFace, MobileFaceNet

DEVICE = "cuda" if torch.cuda.is_available() else "cpu"
AMP = DEVICE == "cuda"


def learning_rate(base, step, per_epoch, epochs):
    """Warmup 1 epoch, lalu turun 10x pada 60%, 80%, dan 90% epoch."""
    if step < per_epoch:
        return base * (step + 1) / per_epoch
    progress = (step // per_epoch) / epochs
    return base * 0.1 ** sum(progress >= p for p in (0.6, 0.8, 0.9))


def make_optimizer(model, head, lr):
    params = list(model.parameters()) + list(head.parameters())
    # Weight decay tidak dikenakan pada batch norm dan PReLU (parameter 1 dimensi).
    groups = [
        {"params": [p for p in params if p.ndim > 1], "weight_decay": 5e-4},
        {"params": [p for p in params if p.ndim <= 1], "weight_decay": 0.0},
    ]
    return torch.optim.SGD(groups, lr=lr, momentum=0.9)


class Trainer:
    def __init__(self, classes, lr):
        self.model = MobileFaceNet().to(DEVICE, memory_format=torch.channels_last)
        self.head = ArcFace(classes).to(DEVICE)
        self.optimizer = make_optimizer(self.model, self.head, lr)
        self.scaler = torch.amp.GradScaler(enabled=AMP)

    def step(self, images, labels, margin):
        self.optimizer.zero_grad(set_to_none=True)
        with torch.autocast(DEVICE, dtype=torch.float16, enabled=AMP):
            embedding = self.model(images.contiguous(memory_format=torch.channels_last))
        loss = self.head(embedding, labels, margin=margin)
        self.scaler.scale(loss).backward()
        self.scaler.step(self.optimizer)
        self.scaler.update()
        return loss.detach()


def prepare(images, augment):
    images = normalize(images.to(DEVICE, non_blocking=True))
    if augment:
        flip = torch.rand(len(images), 1, 1, 1, device=DEVICE) < 0.5
        images = torch.where(flip, images.flip(3), images)
    return images


def loader(dataset, batch, workers, shuffle):
    return torch.utils.data.DataLoader(
        dataset,
        batch_size=batch,
        shuffle=shuffle,
        drop_last=shuffle,
        num_workers=workers,
        pin_memory=AMP,
        persistent_workers=workers > 0,
    )


def split(path, holdout, max_identities):
    """Identitas terakhir sebanyak `holdout` tidak dilatih, dipakai untuk uji."""
    keys, labels, total = scan(path)
    if total < holdout + 2:
        raise SystemExit(f"identitas hanya {total}, kurangi --holdout")
    classes = min(total - holdout, max_identities or total)
    train = np.flatnonzero(labels < classes)
    test = []
    for person in range(total - holdout, total):
        test.extend(np.flatnonzero(labels == person)[:10])
    subset = lambda index: Faces(path, [keys[i] for i in index], labels[index])
    return subset(train), subset(np.asarray(test, dtype=np.int64)), classes


def make_pairs(labels):
    people = [np.flatnonzero(labels == p) for p in np.unique(labels)]
    pairs = []
    for n, person in enumerate(people):
        for k in range(1, len(person)):
            other = (n + k) % len(people)
            if other != n:
                pairs.append((person[0], person[k], True))
                pairs.append((person[0], people[other][k % len(people[other])], False))
    return pairs


def best_accuracy(scores, same):
    """Akurasi tertinggi dari semua ambang "sama jika skor >= ambang"."""
    order = np.argsort(-scores, kind="stable")
    scores, same = scores[order], same[order]
    correct = (~same).sum() + np.cumsum(np.where(same, 1, -1))
    last = np.append(scores[1:] != scores[:-1], True)
    return max((~same).sum(), correct[last].max()) / len(same)


@torch.no_grad()
def evaluate(model, data, batch, workers):
    pairs = make_pairs(data.labels)
    if not pairs:
        return float("nan")
    model.eval()
    embeddings = torch.cat(
        [F.normalize(model(prepare(x, False))).cpu() for x, _ in loader(data, batch, workers, False)]
    )
    model.train()
    a, b, same = (np.asarray(column) for column in zip(*pairs))
    scores = (embeddings[a] * embeddings[b]).sum(1).numpy()
    return best_accuracy(scores, same.astype(bool))


def save(path, **state):
    temporary = path.with_suffix(".tmp")
    torch.save(state, temporary)
    os.replace(temporary, path)


def train(args):
    train_data, test_data, classes = split(args.data, args.holdout, args.max_identities)
    batch = min(args.batch, len(train_data))
    batches = loader(train_data, batch, args.workers, True)
    per_epoch = len(batches)
    print(f"{len(train_data)} foto, {classes} identitas, {per_epoch} step per epoch, device {DEVICE}")
    trainer = Trainer(classes, args.lr)
    out = Path(args.out)
    out.mkdir(parents=True, exist_ok=True)
    checkpoint = out / "last.pt"
    start = 0
    if args.resume:
        state = torch.load(checkpoint, map_location=DEVICE, weights_only=True)
        trainer.model.load_state_dict(state["model"])
        trainer.head.load_state_dict(state["head"])
        trainer.optimizer.load_state_dict(state["optimizer"])
        trainer.scaler.load_state_dict(state["scaler"])
        start = state["epoch"]
        print(f"lanjut dari epoch {start}")

    for epoch in range(start, args.epochs):
        clock, total = time.time(), 0.0
        for step, (images, labels) in enumerate(batches):
            done = epoch * per_epoch + step
            lr = learning_rate(args.lr, done, per_epoch, args.epochs)
            for group in trainer.optimizer.param_groups:
                group["lr"] = lr
            # Margin dinaikkan bertahap selama 2 epoch agar tidak divergen di awal.
            margin = args.margin * min(done / (2 * per_epoch), 1.0)
            loss = trainer.step(prepare(images, True), labels.to(DEVICE), margin)
            total += loss
            if step % 100 == 0:
                value = loss.item()
                if not np.isfinite(value):
                    raise SystemExit(f"loss tidak valid di step {step}; turunkan --lr")
                speed = (step + 1) * batch / (time.time() - clock)
                print(f"epoch {epoch + 1} step {step}/{per_epoch} loss {value:.3f} lr {lr:.4f} {speed:.0f} foto/dtk", flush=True)
        mean = float(total) / per_epoch
        save(
            checkpoint,
            model=trainer.model.state_dict(),
            head=trainer.head.state_dict(),
            optimizer=trainer.optimizer.state_dict(),
            scaler=trainer.scaler.state_dict(),
            epoch=epoch + 1,
        )
        accuracy = evaluate(trainer.model, test_data, batch, args.workers)
        print(f"epoch {epoch + 1}/{args.epochs} selesai: loss {mean:.3f}, {time.time() - clock:.0f} dtk, akurasi uji {accuracy:.2%}", flush=True)


def bench(args):
    """Ukur kecepatan GPU saja, lalu GPU bersama pembacaan data asli."""
    train_data, _, classes = split(args.data, 200, None)
    trainer = Trainer(classes, 0.01)
    images = torch.randint(0, 256, (args.batch, 3, 112, 112), dtype=torch.uint8)
    labels = torch.randint(0, classes, (args.batch,), device=DEVICE)

    def measure(name, next_batch):
        for _ in range(5):  # pemanasan
            x, y = next_batch()
            trainer.step(prepare(x, True), y.to(DEVICE), 0.5).item()
        clock = time.time()
        for _ in range(args.steps):
            x, y = next_batch()
            loss = trainer.step(prepare(x, True), y.to(DEVICE), 0.5)
        loss.item()  # tunggu antrean GPU selesai
        speed = args.batch * args.steps / (time.time() - clock)
        hours = len(train_data) * 26 / speed / 3600
        print(f"{name}: {speed:.0f} foto/dtk; {len(train_data)} foto x 26 epoch = {hours:.1f} jam", flush=True)

    print(f"device {DEVICE}" + (f" ({torch.cuda.get_device_name(0)})" if AMP else ""))
    measure("GPU saja", lambda: (images, labels))
    batches = iter(loader(train_data, args.batch, args.workers, True))
    measure("GPU + baca data", lambda: next(batches))


class Normalized(torch.nn.Module):
    def __init__(self, model):
        super().__init__()
        self.model = model

    def forward(self, x):
        return F.normalize(self.model(x))


def export(args):
    """Ekspor ke ONNX untuk dijalankan aplikasi Rust. Output sudah dinormalisasi L2."""
    model = MobileFaceNet()
    model.load_state_dict(torch.load(args.checkpoint, map_location="cpu", weights_only=True)["model"])
    example = torch.zeros(1, 3, 112, 112)
    torch.onnx.export(
        Normalized(model).eval(),
        (example,),
        args.onnx,
        input_names=["image"],
        output_names=["embedding"],
        dynamo=True,
        external_data=False,
    )
    print(f"tersimpan: {args.onnx}")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    commands = parser.add_subparsers(dest="command", required=True)
    for name in ("bench", "train"):
        command = commands.add_parser(name)
        command.add_argument("--data", required=True)
        command.add_argument("--batch", type=int, default=256)
        command.add_argument("--workers", type=int, default=4)
        if name == "bench":
            command.add_argument("--steps", type=int, default=50)
        else:
            command.add_argument("--out", default="runs/default")
            command.add_argument("--epochs", type=int, default=26)
            command.add_argument("--lr", type=float, default=0.1)
            command.add_argument("--margin", type=float, default=0.5)
            command.add_argument("--holdout", type=int, default=200)
            command.add_argument("--max-identities", type=int)
            command.add_argument("--resume", action="store_true")
    command = commands.add_parser("export")
    command.add_argument("--checkpoint", required=True)
    command.add_argument("--onnx", default="buntuface.onnx")
    args = parser.parse_args()
    torch.backends.cudnn.benchmark = True
    {"bench": bench, "train": train, "export": export}[args.command](args)


if __name__ == "__main__":
    main()
