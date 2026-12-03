# Releasing iuv

Push a version tag such as `v0.1.0`. The [release workflow](../.github/workflows/release.yml) builds archives for macOS, Windows, and Linux (amd64 and arm64), publishes `checksums.txt`, and marks tags such as `v0.2.0-rc.1` as prereleases.

After the stable release and its assets are available:

1. **Homebrew:** Update the version and both macOS URLs and SHA-256 values in [`Formula/iuv.rb`](../Formula/iuv.rb) using the new release's `checksums.txt`. The main repository is the tap: once the formula reaches the default branch, users can run `brew update` and `brew upgrade zhaoblake/iuv/iuv`. Verify the formula with `brew test zhaoblake/iuv/iuv` after installing or upgrading it.
2. **WinGet:** Create a manifest set under `packaging/winget/<version>/` based on the previous version. Use the version without `v` for `PackageVersion`, exact asset URLs for each architecture, and the corresponding SHA-256 values from `checksums.txt`. Use the schema recommended by [winget-pkgs](https://github.com/microsoft/winget-pkgs/blob/master/doc/manifest/README.md). The [WinGet workflow](../.github/workflows/winget.yml) tests the latest manifest on Windows x64. To validate and install from a local checkout on Windows:

   ```powershell
   winget validate --manifest .\packaging\winget\0.1.0
   # Run the settings command in an elevated terminal.
   winget settings --enable LocalManifestFiles
   winget install --manifest .\packaging\winget\0.1.0
   iuv version
   ```

   Submit just the new version's three YAML files to `microsoft/winget-pkgs` under `manifests/z/zhaoblake/iuv/<version>/`. Follow its [submission checklist](https://github.com/microsoft/winget-pkgs/blob/master/doc/FirstContribution.md). For the first version, document `winget install --id zhaoblake.iuv --exact --source winget` as available only after the package is in the public source.
