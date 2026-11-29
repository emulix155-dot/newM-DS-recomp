# NSMB DS Remastered — Unified Windows EXE

Version: 0.3.0-alpha

The single user-facing executable is `release/NSMB-DS-Remastered.exe`.

## First launch

Place the EXE in the `release/` directory of a complete checkout of this repository (including recursive submodules). Launch it and provide a clean personal New Super Mario Bros. DS USA A2DE revision 0 ROM, or drag the `.nds` file onto the EXE.

The EXE verifies the ROM and starts `tools/build_windows.ps1`. The native output is staged in `release/game_data/`. On later launches, run the same EXE without arguments; it detects the staged game and launches it.

## Build prerequisites

- Windows x64 and PowerShell
- Complete repository checkout with submodules
- MSYS2 UCRT64 with GCC, CMake, Ninja and SDL3
- Python 3.11+ with `ndspy`

The EXE contains the combined launcher/builder control logic. It does **not** embed the repository sources, compiler toolchain, title-specific static code banks, or the user's copyrighted ROM. Those are needed to produce the local native game data on first launch.

## Accepted ROM

- USA A2DE, revision 0
- 33,554,432 bytes
- SHA-1: `a22713711b5cd58dfbafc9688dadea66c59888ce`
- SHA-256: `9f67fef1b4c73e966767f6153431ada3751dc1b0da2c70f386c14a5e3017f354`

## Current limitations

This remains an experimental recompilation. The requested New Super Mario Bros. Wii character/model replacement is not implemented. The configured 8x option applies to the 3D raster path and still requires in-game validation. The CI runner compile does not constitute a successful build or gameplay test of the full title-specific ROM.

Never upload or redistribute the ROM or the generated local `game_data/` folder.
