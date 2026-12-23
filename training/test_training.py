import math

import numpy as np
import torch

from model import ArcFace, MobileFaceNet
from train import best_accuracy, learning_rate


def test_model_shape_and_size():
    model = MobileFaceNet().eval()
    assert model(torch.zeros(2, 3, 112, 112)).shape == (2, 128)
    assert 900_000 < sum(p.numel() for p in model.parameters()) < 1_200_000


def test_arcface_margin():
    head = ArcFace(2, 2)
    head.weight.data = torch.eye(2)
    loss = head(torch.tensor([[0.6, 0.8]]), torch.tensor([0]), scale=4.0, margin=0.5)
    a, b = 4 * math.cos(math.acos(0.6) + 0.5), 4 * 0.8
    assert abs(loss.item() + a - math.log(math.exp(a) + math.exp(b))) < 1e-4


def test_threshold_search():
    assert best_accuracy(np.array([0.9, 0.8, 0.2, 0.1]), np.array([True, True, False, False])) == 1.0
    assert best_accuracy(np.array([0.5, 0.5]), np.array([True, False])) == 0.5


def test_learning_rate():
    assert learning_rate(0.1, 0, 10, 10) == 0.01
    assert math.isclose(learning_rate(0.1, 60, 10, 10), 0.01)
