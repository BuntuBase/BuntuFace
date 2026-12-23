"""Pembaca HSFace10K: LMDB berisi msgpack [jpeg, label]."""

import io

import lmdb
import msgpack
import numpy as np
import torch
from PIL import Image


def open_lmdb(path):
    return lmdb.open(path, subdir=False, readonly=True, lock=False, readahead=False, meminit=False)


def scan(path):
    """Kembalikan (keys, labels, jumlah identitas); label dipetakan ke 0..n-1."""
    keys, labels = [], []
    env = open_lmdb(path)
    with env.begin() as txn:
        for key, value in txn.cursor():
            if not key.startswith(b"__"):
                keys.append(key)
                labels.append(msgpack.unpackb(value)[1])
    env.close()
    unique, labels = np.unique(np.asarray(labels, dtype=np.int64), return_inverse=True)
    order = np.argsort(labels, kind="stable")
    return [keys[i] for i in order], labels[order], len(unique)


class Faces(torch.utils.data.Dataset):
    def __init__(self, path, keys, labels):
        self.path, self.keys, self.labels = path, keys, labels
        self.env = None  # dibuka per worker

    def __len__(self):
        return len(self.keys)

    def __getitem__(self, i):
        if self.env is None:
            self.env = open_lmdb(self.path)
        with self.env.begin() as txn:
            jpeg = msgpack.unpackb(txn.get(self.keys[i]))[0]
        image = Image.open(io.BytesIO(jpeg)).convert("RGB")
        if image.size != (112, 112):
            image = image.resize((112, 112))
        return torch.from_numpy(np.array(image)).permute(2, 0, 1), int(self.labels[i])


def normalize(images):
    return (images.float() - 127.5) / 128.0
