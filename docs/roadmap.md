# Roadmap

What the application does today is in the [README](../README.md), how it is built in the [architecture](architecture.md), and what changed in each release in the [changelog](../CHANGELOG.md). Work in progress and checks on real devices are in the [issues](https://github.com/magellanica-app/magellanica-photos/issues).

## Planned

- [Import from iCloud](https://github.com/magellanica-app/magellanica-photos/issues/17)
- [Lightroom XMP sidecars](https://github.com/magellanica-app/magellanica-photos/issues/18)
- [Motion photos from OPPO and older Huawei phones](https://github.com/magellanica-app/magellanica-photos/issues/20)
- [Finding the same object or place](https://github.com/magellanica-app/magellanica-photos/issues/21), an experiment
- [Sign-in with Apple and Yandex ID](https://github.com/magellanica-app/magellanica-photos/issues/22)
- [HDR tone mapping on AMD graphics](https://github.com/magellanica-app/magellanica-photos/issues/9)
- [Selecting a month or a filtered set of photos](https://github.com/magellanica-app/magellanica-photos/issues/64)
- [Exporting the library](https://github.com/magellanica-app/magellanica-photos/issues/65) with file names, albums, descriptions and tags

## What has to keep working

- **Permissions:** another user's photo answers 404 by direct address until it is shared.
- **Restarts:** a restart during processing loses no jobs, and every photo ends up with previews or a clear error.
- **Folder scans:** a second scan of the same folder adds nothing, and the source folder stays unchanged.
- **Backups:** a dump restores on a clean installation.
- **Speed:** the import times under [Warm processes](deployment.md#warm-processes).
