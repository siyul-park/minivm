# Runs windows/amd64 programs on an arm64 host. QEMU executes Wine itself, not
# only the program: Wine sets up segment descriptors that Rosetta rejects, and
# WINELOADERNOEXEC stops it from re-executing its loader outside QEMU.
FROM debian:trixie-slim
RUN dpkg --add-architecture amd64 \
	&& apt-get update \
	&& apt-get install -y --no-install-recommends qemu-user wine64:amd64 \
	&& rm -rf /var/lib/apt/lists/*
ENV WINEDEBUG=-all WINELOADERNOEXEC=1
# The first run creates Wine's prefix, so every container starts with one.
RUN ["qemu-x86_64", "/usr/lib/wine/wine64", "cmd", "/c", "exit"]
ENTRYPOINT ["qemu-x86_64", "/usr/lib/wine/wine64"]
