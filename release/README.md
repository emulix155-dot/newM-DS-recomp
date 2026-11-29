# NSMB DS Remastered — Portable Windows Builder

The release ZIP contains a native Windows GUI application and its complete local build support.

## Getting started

1. Extract the **entire ZIP** into a writable local folder. Keep the `Support` folder beside `NSMB-DS-Remastered.exe`.
2. Open `NSMB-DS-Remastered.exe`.
3. Browse for your own clean USA A2DE revision 0 ROM, or drag the `.nds` file into the window.
4. Select **Build**. The window displays build output, elapsed time and errors.
5. When the build completes, select **Play**. On subsequent launches, Play is available directly.

The package includes the source checkout and submodules, MSYS2 UCRT64 GCC/CMake/Ninja/SDL3, and Python with ndspy. A separate MSYS2 or Python installation is not required. Internet access is not required for the local build once the ZIP has been fully extracted.

## Package layout

- `NSMB-DS-Remastered.exe`: graphical Build/Play front end
- `Support/source/`: complete source tree and initialized submodules
- `Support/msys64/ucrt64/`: Windows compiler and SDL3/CMake/Ninja toolchain
- `Support/python/`: Python runtime with ndspy
- `game_data/`: generated locally after a successful build; contains the local ROM copy and native executables

Do not separate the EXE from the Support folder. Extract to a writable local disk rather than launching the EXE from inside the ZIP or from a read-only/network folder.

## Accepted ROM

- USA A2DE, revision 0
- 33,554,432 bytes
- SHA-1: `a22713711b5cd58dfbafc9688dadea66c59888ce`
- SHA-256: `9f67fef1b4c73e966767f6153431ada3751dc1b0da2c70f386c14a5e3017f354`

The ROM is not included in the release ZIP. The builder verifies it before building and copies it to the local `game_data/` output directory. Never upload or redistribute the ROM or locally generated game data.

## Current limitations

This remains an experimental recompilation. New Super Mario Bros. Wii character/model replacement is not implemented. The configured 8x option applies to the 3D raster path and still needs in-game validation. CI verifies the builder GUI and generic runner compilation; it does not certify complete campaign gameplay.
