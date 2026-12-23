"""MobileFaceNet (arXiv:1804.07573) dan ArcFace (arXiv:1801.07698), dilatih dari nol."""

import math

import torch
import torch.nn.functional as F
from torch import nn

INPUT_SIZE = 112
EMBEDDING_DIM = 128


def conv(cin, cout, kernel=1, stride=1, padding=0, groups=1, act=True):
    layers = [
        nn.Conv2d(cin, cout, kernel, stride, padding, groups=groups, bias=False),
        nn.BatchNorm2d(cout),
    ]
    if act:
        layers.append(nn.PReLU(cout))
    return nn.Sequential(*layers)


class Bottleneck(nn.Module):
    def __init__(self, cin, cout, expansion, stride):
        super().__init__()
        hidden = cin * expansion
        self.body = nn.Sequential(
            conv(cin, hidden),
            conv(hidden, hidden, 3, stride, 1, groups=hidden),
            conv(hidden, cout, act=False),
        )
        self.residual = stride == 1 and cin == cout

    def forward(self, x):
        return x + self.body(x) if self.residual else self.body(x)


class MobileFaceNet(nn.Module):
    """Input [N, 3, 112, 112] RGB, (x - 127.5) / 128. Output embedding [N, 128]."""

    def __init__(self):
        super().__init__()
        layers = [conv(3, 64, 3, 2, 1), conv(64, 64, 3, 1, 1, groups=64)]
        channels = 64
        # (expansion, channel, ulang, stride blok pertama)
        for expansion, out, repeat, stride in [
            (2, 64, 5, 2),
            (4, 128, 1, 2),
            (2, 128, 6, 1),
            (4, 128, 1, 2),
            (2, 128, 2, 1),
        ]:
            for i in range(repeat):
                layers.append(Bottleneck(channels, out, expansion, stride if i == 0 else 1))
                channels = out
        layers += [
            conv(128, 512),
            conv(512, 512, 7, groups=512, act=False),
            conv(512, EMBEDDING_DIM, act=False),
        ]
        self.layers = nn.Sequential(*layers)

    def forward(self, x):
        return self.layers(x).flatten(1)


class ArcFace(nn.Module):
    def __init__(self, classes, dim=EMBEDDING_DIM):
        super().__init__()
        self.weight = nn.Parameter(torch.empty(classes, dim))
        nn.init.normal_(self.weight, std=0.01)

    def forward(self, embedding, labels, scale=64.0, margin=0.5):
        cosine = F.normalize(embedding.float()) @ F.normalize(self.weight).t()
        cosine = cosine.clamp(-1 + 1e-7, 1 - 1e-7)
        index = labels[:, None]
        target = cosine.gather(1, index)
        sine = (1 - target.square()).clamp(1e-7, 1).sqrt()
        phi = target * math.cos(margin) - sine * math.sin(margin)
        # Jika theta + m > pi, pakai penalti linear supaya tetap monoton.
        phi = torch.where(target > math.cos(math.pi - margin), phi, target - math.sin(margin) * margin)
        logits = cosine.scatter(1, index, phi) * scale
        return F.cross_entropy(logits, labels)
