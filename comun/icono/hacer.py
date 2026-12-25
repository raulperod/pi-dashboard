"""Hace go.ico, blood.ico y los logos del README a partir de original.webp. Uso: python hacer.py

Pone el dibujo en blanco sobre un cuadro con el color de cada lenguaje. Necesita Pillow, numpy y
OpenCV.
"""
from pathlib import Path

import cv2
import numpy as np
from PIL import Image, ImageDraw

AQUI = Path(__file__).parent
LOGOS = AQUI.parents[1] / "docs" / "img"
FONDOS = {
    "blood": (0xDC, 0x1F, 0x3A),  # el rojo de blood-lang.org
    "go": (0x00, 0x7D, 0x9C),  # el azul de go.dev
}
TAMANOS = [16, 20, 24, 28, 32, 40, 42, 48, 56, 64, 84, 96, 128, 256]

OSCURO = 28  # el fondo del dibujo original
CENTRO, ALTO = (627, 603), 804  # dónde está el dibujo en el original y cuánto mide
DETALLE_DESDE = 40  # con menos pixeles la lista se empasta: queda solo el pulso, más grande
PULSO = [(395, 690), (505, 690), (578, 545), (672, 800), (738, 620), (775, 690), (860, 690)]
PULSO_CHICO = [(440, 680), (535, 680), (600, 560), (665, 790), (720, 680), (815, 680)]


def leer():
    """Devuelve qué tan claro es cada punto (0 fondo, 1 blanco) del dibujo original."""
    a = np.asarray(Image.open(AQUI / "original.webp").convert("RGBA"), np.float32)
    alfa = a[..., 3] / 255
    gris = a[..., :3].mean(2) * alfa + OSCURO * (1 - alfa)
    return np.clip((gris - 34) / (250 - 34), 0, 1)


def sencillo(claro, n):
    """El mismo dibujo para tamaños chicos: sin lista y con el pulso centrado y más grueso."""
    c = claro.copy()
    dentro = np.zeros_like(c, np.uint8)
    cv2.ellipse(dentro, (627, 657), (300, 165), 0, 0, 360, 1, cv2.FILLED)
    _, partes = cv2.connectedComponents((c > 0.15).astype(np.uint8))
    for i in range(1, partes.max() + 1):
        esta = partes == i
        if dentro[esta].mean() > 0.9:
            c[cv2.dilate(esta.astype(np.uint8), np.ones((9, 9), np.uint8)) > 0] = 0
        elif n <= 20 and np.where(esta)[0].max() < 400:
            # Las hojas van llenas, para que no se vean grises.
            ys, xs = np.where(esta)
            cv2.fillConvexPoly(c, cv2.convexHull(np.column_stack([xs, ys]).astype(np.int32)), 1.0)
    if n <= 20:
        c = cv2.dilate(c, cv2.getStructuringElement(cv2.MORPH_ELLIPSE, (19, 19)))
    grueso = round(910 / n * (1.15 if n <= 20 else 1.7))
    trazo = np.zeros((c.shape[0] * 2, c.shape[1] * 2), np.uint8)
    cv2.polylines(trazo, [np.array(PULSO_CHICO if n <= 20 else PULSO, np.int32) * 2], False, 255, grueso * 2, cv2.LINE_AA)
    return np.maximum(c, cv2.resize(trazo, c.shape[::-1], interpolation=cv2.INTER_AREA) / 255)


def reducir(claro, n):
    """El dibujo centrado en un cuadro de n pixeles. En los chicos ocupa más, para que se lea."""
    parte = 0.88 if n <= 20 else 0.85 if n < DETALLE_DESDE else 0.76
    margen, medio = 400, ALTO / parte / 2
    x, y = (v + margen for v in CENTRO)
    im = Image.fromarray(np.pad(claro, margen).astype(np.float32))
    return np.clip(np.asarray(im.resize((n, n), Image.Resampling.BOX, (x - medio, y - medio, x + medio, y + medio))), 0, 1)


def cuadro(n):
    """La forma del fondo: esquinas apenas redondeadas y, desde 40 pixeles, un poco de aire."""
    aire = 0 if n < DETALLE_DESDE else round(n * 0.03)
    veces = 8
    im = Image.new("L", (n * veces, n * veces))
    ImageDraw.Draw(im).rounded_rectangle((aire * veces, aire * veces, (n - aire) * veces - 1, (n - aire) * veces - 1),
                                         radius=(n - 2 * aire) * 0.12 * veces, fill=255)
    return np.asarray(im.resize((n, n), Image.Resampling.BOX), np.float32)


def icono(blanco, color):
    b = blanco[..., None]
    rgb = np.array(color, np.float32) * (1 - b) + 255 * b
    return Image.fromarray(np.dstack([rgb, cuadro(len(blanco))]).round().astype(np.uint8))


if __name__ == "__main__":
    original = leer()
    dibujos = {n: reducir(original if n >= DETALLE_DESDE else sencillo(original, n), n) for n in TAMANOS}
    for nombre, color in FONDOS.items():
        imagenes = [icono(dibujos[n], color) for n in reversed(TAMANOS)]
        imagenes[0].save(AQUI / f"{nombre}.ico", sizes=[(n, n) for n in TAMANOS], append_images=imagenes[1:])
        imagenes[0].save(LOGOS / f"logo-{nombre}.png", optimize=True)
