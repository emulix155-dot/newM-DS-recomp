# New Super Mario Bros. DS - Static Recompilation (Experimental)

Experimental static recompilation project for New Super Mario Bros. DS (Nintendo DS), based on the `ndsrecomp` architecture.

## Target Metadata

* **Primary ROM:** `roms/New Super Mario Bros. (USA).nds`
* **Game Code:** `A2DE` (Revision 0)
* **ROM SHA-1:** `a22713711b5cd58dfbafc9688dadea66c59888ce`
* **ARM9:** Base `0x02000000`, Entry `0x02000800`, Uncompressed size 581,776 bytes
* **ARM7:** Base `0x02380000`, Entry `0x02380000`, Size 165,536 bytes
* **Overlays:** 131 overlays cataloged in `generated/inputs/overlays.json`
* **Save Type:** EEPROM 8 KB (64 Kbit)

## Project Structure

* `assets/`: Box art and graphical assets for the launcher.
* `config/`: Metadata extracted from the decompiled project (NSMB-Decomp A2DE).
  * `symbols.txt`: Boundaries and calling conventions for 1,367+ functions.
  * `delinks.txt`: Code and data sections (.text, .rodata, .init).
  * `relocs.txt`: Pointer and call relocation table.
* `generated/inputs/`: Uncompressed binaries and TOML manifests for the compiler.
* `ndsrecomp/`: Junction to the `ndsrecomp` framework.
* `src/launcher_main.cpp`: recomp-ui graphical frontend with display options and a 60 FPS limit.
* `tools/prepare_nsmb.py`: Python pipeline for ROM extraction and configuration file generation.

## Graphics defaults and current scope

The NSMB launcher exposes **Settings → DISPLAY → Internal resolution** with
1x, 2x, 4x, and 8x choices. The Windows launcher defaults to **8x internal
3D raster resolution** and the **OpenGL 4.3 compute renderer**; 8x requires
that renderer. The runner also receives **4x texture upscale** by default.
This is a renderer-level 3D raster multiplier and texture-cache upscale, not a
promise that every 2D layer or the full display surface is rendered at 8x.

The current build recompiles the original DS A2DE ROM. It does **not** yet
replace the DS character models or textures with assets from New Super Mario
Bros. Wii. Wii asset conversion/retargeting remains a separate future task.

The launcher uses the checked-in North American NSMB DS cover at
`assets/boxart_nsmb_us.tga`; the staged runtime path is
`assets/img/boxart.tga`.

## Build Requirements

* **Toolchain:** MSYS2 MinGW64 (`C:\msys64\mingw64\bin\gcc.exe`, `g++.exe`, `ninja.exe`, `cmake.exe`).
* **Dependencies:** SDL3, OpenGL 4.3, Python with `ndspy`.
