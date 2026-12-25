# Compila programas de Blood para la Raspberry Pi (Linux arm64) sin instalar nada en la PC.
# El contexto es la carpeta con el archivo de Blood ya verificado con SHA256SUMS.txt.
FROM debian:trixie
RUN apt-get update \
 && apt-get install -y --no-install-recommends ca-certificates clang file git lld crossbuild-essential-arm64 \
 && rm -rf /var/lib/apt/lists/*
COPY blood-0.0.21-linux-x86_64.tar.gz /tmp/blood.tar.gz
RUN mkdir -p /opt/blood && tar -xzf /tmp/blood.tar.gz -C /opt/blood && rm /tmp/blood.tar.gz
ENV PATH="/opt/blood:${PATH}"
RUN blood --version
WORKDIR /trabajo
