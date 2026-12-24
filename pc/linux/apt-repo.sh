#!/bin/sh
# Adds packages to the apt repository on the website, and signs it with the
# only secret key in the gpg keyring.
# Usage: apt-repo.sh GH_PAGES_CHECKOUT PACKAGE.deb...
set -eu
repo=$1/apt
shift

mkdir -p "$repo/pool" "$repo/dists/stable/main/binary-amd64"
for deb; do
    cp "$deb" "$repo/pool/$(dpkg-deb -f "$deb" Package)_$(dpkg-deb -f "$deb" Version)_$(dpkg-deb -f "$deb" Architecture).deb"
done
cd "$repo"

list=dists/stable/main/binary-amd64
apt-ftparchive packages pool > "$list/Packages"
gzip -9nkf "$list/Packages"
# GitHub caches files for some minutes. Finding the lists by their hash keeps
# apt from mixing an old list with a new Release file.
mkdir -p "$list/by-hash/SHA256" "$list/by-hash/SHA512"
for file in "$list/Packages" "$list/Packages.gz"; do
    cp "$file" "$list/by-hash/SHA256/$(sha256sum "$file" | cut -d' ' -f1)"
    cp "$file" "$list/by-hash/SHA512/$(sha512sum "$file" | cut -d' ' -f1)"
done

rm -f dists/stable/Release dists/stable/InRelease dists/stable/Release.gpg
release=$(mktemp)
trap 'rm -f "$release"' EXIT
apt-ftparchive \
    -o APT::FTPArchive::Release::Origin=Micbogle \
    -o APT::FTPArchive::Release::Label=Micbogle \
    -o APT::FTPArchive::Release::Suite=stable \
    -o APT::FTPArchive::Release::Codename=stable \
    -o APT::FTPArchive::Release::Architectures=amd64 \
    -o APT::FTPArchive::Release::Components=main \
    -o APT::FTPArchive::Release::Acquire-By-Hash=yes \
    release dists/stable > "$release"
install -m644 "$release" dists/stable/Release
gpg --batch --yes --armor --detach-sign -o dists/stable/Release.gpg dists/stable/Release
gpg --batch --yes --clearsign -o dists/stable/InRelease dists/stable/Release
gpg --batch --yes --export > micbogle.gpg
