# NSMB DS Remastered — Windows GUI Builder

The user-facing program is `release/NSMB-DS-Remastered.exe`, a native Windows graphical application.

## Builder window

- Browse for or drag and drop a clean USA A2DE revision 0 ROM.
- Select **Build** to verify the image and start the local native build.
- Build output, elapsed time, and errors appear in the window; no terminal window is shown.
- Select **Play** when the native game launcher has been produced.
- On later launches, the same executable detects `release/game_data/` and enables Play.

## Important prerequisites

This executable is the graphical frontend; it is not a fully self-contained offline build environment. It must be placed in the `release/` directory of a complete source checkout with recursive submodules. The build script also requires Windows x64, PowerShell, MSYS2 UCRT64 with GCC/CMake/Ninja/SDL3, and Python 3.11+ with `ndspy`.

The current release pipeline compiles and tests the GUI executable and the generic native runner. It does not compile the title-specific game data, because that requires the user's local ROM and a complete Windows build toolchain. The native game must be built locally from the user's own clean ROM.

## Accepted ROM

- USA A2DE, revision 0
- 33,554,432 bytes
- SHA-1: `a22713711b5cd58dfbafc9688dadea66c59888ce`
- SHA-256: `9f67fef1b4c73e966767f6153431ada3751dc1b0da2c70f386c14a5e3017f354`

## Current limitations

This remains an experimental recompilation. New Super Mario Bros. Wii character/model replacement is not implemented. The configured 8x option applies to the 3D raster path and still needs in-game validation. CI runner compilation is not a claim that the complete game has been built or validated.

Never upload or redistribute the ROM or the locally generated `release/game_data/` folder.
