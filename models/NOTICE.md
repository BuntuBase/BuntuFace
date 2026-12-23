# Model

| File | Isi | Sumber dan lisensi |
|---|---|---|
| `buntuface.onnx` | Pengenal wajah MobileFaceNet, input wajah 112x112 RGB, output embedding 128 | Dilatih dari `training/` di repo ini. Lihat catatan lisensi data di README |
| `face_detection_yunet_2023mar.onnx` | Detektor wajah YuNet dengan 5 titik wajah (mata, hidung, sudut mulut), input 640x640 BGR | [OpenCV Zoo](https://github.com/opencv/opencv_zoo/tree/main/models/face_detection_yunet), lisensi MIT (`LICENSE-yunet.txt`). SHA-256 `8f2383e4dd3cfbb4553ea8718107fc0423210dc964f9f4280604804ed2552fa4` |

API memakai YuNet untuk menemukan wajah, lalu meluruskannya ke posisi 5 titik standar ArcFace (112x112) sebelum masuk `buntuface.onnx`, sama seperti wajah di data training.
