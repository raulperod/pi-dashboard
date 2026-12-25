"""Hace pi-dashboard.ico a partir de original.webp. Uso: python hacer.py

Conserva el dibujo y cambia solo el contorno, que en el original quedó difuso y pixelado al
quitarle el fondo. Necesita Pillow, numpy y OpenCV.
"""
from pathlib import Path

import cv2
import numpy as np
from PIL import Image

AQUI = Path(__file__).parent
OSCURO = np.array([28, 28, 30], np.float32)  # el fondo del dibujo original
TAMANOS = [16, 20, 24, 28, 32, 40, 42, 48, 56, 64, 84, 96, 128, 256]
CONTORNO = 54  # ancho del borde oscuro, en puntos del original
DETALLE_DESDE = 40  # con menos pixeles la lista se empasta: queda solo el pulso, más grande
PULSO_CHICO = [(440, 680), (535, 680), (600, 560), (665, 790), (720, 680), (815, 680)]
LADO_APROX = 910  # lo que mide el dibujo con su contorno, para calcular gruesos
PULSO = [(395, 690), (505, 690), (578, 545), (672, 800), (738, 620), (775, 690), (860, 690)]


def leer():
    """Devuelve qué tan claro es cada punto (0 oscuro, 1 blanco) sobre el fondo del dibujo."""
    im = Image.open(AQUI / "original.webp").convert("RGBA")
    a = np.asarray(im, np.float32)
    alfa = a[..., 3:] / 255
    gris = (a[..., :3] * alfa + OSCURO * (1 - alfa)).mean(2)
    return np.clip((gris - 34) / (250 - 34), 0, 1)


def silueta(claro):
    """La frambuesa rellena, con un borde parejo alrededor."""
    forma = (claro > 0.5).astype(np.uint8)
    bordes, _ = cv2.findContours(forma, cv2.RETR_EXTERNAL, cv2.CHAIN_APPROX_NONE)
    llena = cv2.drawContours(np.zeros_like(forma), bordes, -1, 1, cv2.FILLED)
    # El centro queda abierto por arriba, así que se rellena después de crecer.
    cerrada = cv2.dilate(llena, cv2.getStructuringElement(cv2.MORPH_ELLIPSE, (61, 61)))
    bordes, _ = cv2.findContours(cerrada, cv2.RETR_EXTERNAL, cv2.CHAIN_APPROX_NONE)
    centro = cv2.drawContours(np.zeros_like(forma), bordes, -1, 1, cv2.FILLED) - cerrada
    llena = np.maximum(llena, cv2.dilate(centro, cv2.getStructuringElement(cv2.MORPH_ELLIPSE, (71, 71))))
    lejos = cv2.distanceTransform(1 - llena, cv2.DIST_L2, cv2.DIST_MASK_PRECISE)
    # Se crece de más y se regresa: así los rincones entre hojas y fruta quedan redondeados.
    extra = 40
    grande = (lejos <= CONTORNO + extra).astype(np.uint8)
    adentro = cv2.distanceTransform(grande, cv2.DIST_L2, cv2.DIST_MASK_PRECISE)
    return np.clip(adentro - extra + 0.5, 0, 1)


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
    grueso = round(LADO_APROX / n * (1.15 if n <= 20 else 1.7))
    if n <= 20:
        # Las hojas van llenas y la orilla un poco más ancha, para que no se vean grises.
        for i in range(1, partes.max() + 1):
            ys, xs = np.where(partes == i)
            if ys.max() < 400:
                hoja = cv2.convexHull(np.column_stack([xs, ys]).astype(np.int32))
                cv2.fillConvexPoly(c, hoja, 1.0)
        c = cv2.dilate(c, cv2.getStructuringElement(cv2.MORPH_ELLIPSE, (19, 19)))
    trazo = np.zeros((c.shape[0] * 2, c.shape[1] * 2), np.uint8)
    cv2.polylines(trazo, [np.array(PULSO_CHICO if n <= 20 else PULSO, np.int32) * 2], False, 255, grueso * 2, cv2.LINE_AA)
    trazo = cv2.resize(trazo, c.shape[::-1], interpolation=cv2.INTER_AREA)
    return np.maximum(c, trazo / 255)


def cuadro(alfa):
    ys, xs = np.where(alfa > 0)
    cx, cy = (xs.min() + xs.max() + 1) / 2, (ys.min() + ys.max() + 1) / 2
    lado = max(xs.max() - xs.min(), ys.max() - ys.min()) + 1
    return cx - lado / 2, cy - lado / 2, lado


def reducir(m, caja, n):
    x, y, lado = caja
    im = Image.fromarray(m.astype(np.float32), "F")
    return np.clip(np.asarray(im.resize((n, n), Image.Resampling.BOX, (x, y, x + lado, y + lado))), 0, 1)


def icono(claro, alfa, caja, n):
    a, c = reducir(alfa, caja, n), reducir(claro, caja, n)
    c = np.clip(c / np.maximum(a, 1e-3), 0, 1)[..., None]
    rgb = OSCURO * (1 - c) + 255 * c
    return Image.fromarray(np.dstack([rgb, a * 255]).round().astype(np.uint8), "RGBA")


def todos():
    claro = leer()
    alfa = silueta(claro)
    claro = claro * (alfa > 0)
    caja = cuadro(alfa)
    return {n: icono(claro if n >= DETALLE_DESDE else sencillo(claro, n), alfa, caja, n) for n in TAMANOS}


if __name__ == "__main__":
    imagenes = todos()
    grande = imagenes[max(TAMANOS)]
    grande.save(AQUI / "pi-dashboard.ico", sizes=[(n, n) for n in TAMANOS],
                append_images=[imagenes[n] for n in TAMANOS if n != max(TAMANOS)])
