#include "recomp_launcher.h"
#include "launcher_profile.h"

#include <windows.h>

#include <array>
#include <cstdio>
#include <cstring>
#include <filesystem>
#include <fstream>
#include <string>

namespace {
namespace fs = std::filesystem;

constexpr char kKnownSha1[] =
    "a22713711b5cd58dfbafc9688dadea66c59888ce";

struct ModState {
    bool adaptive_widescreen = false;
    bool lock_60fps = true;
    fs::path state_path;
    std::string error;
};

template <size_t N>
void copy_text(char (&target)[N], const char* source) {
    std::snprintf(target, N, "%s", source ? source : "");
}

void load_mod_state(ModState& state) {
    std::ifstream input(state.state_path);
    std::string line;
    while (std::getline(input, line)) {
        if (line == "adaptive_widescreen=1")
            state.adaptive_widescreen = true;
        else if (line == "adaptive_widescreen=0")
            state.adaptive_widescreen = false;
        else if (line == "lock_60fps=1")
            state.lock_60fps = true;
        else if (line == "lock_60fps=0")
            state.lock_60fps = false;
    }
}

void save_mod_state(const ModState& state) {
    std::ofstream output(state.state_path);
    output << "adaptive_widescreen=" << (state.adaptive_widescreen ? "1" : "0") << "\n";
    output << "lock_60fps=" << (state.lock_60fps ? "1" : "0") << "\n";
}

int mod_feature_count(void*) {
    return 2;
}

int mod_feature_get(void* context, int index,
                    RecompLauncherCModFeature* output) {
    if (!context || !output) return 0;
    const auto* state = static_cast<const ModState*>(context);
    std::memset(output, 0, sizeof(*output));
    if (index == 0) {
        copy_text(output->id, "adaptive-widescreen");
        copy_text(output->package_id, "nsmb-adaptive-widescreen");
        copy_text(output->package_version, "0.1.0");
        copy_text(output->package_name, "NSMB Adaptive Widescreen");
        copy_text(output->name, "Adaptive Widescreen");
        copy_text(output->author, "ndsrecomp");
        copy_text(
            output->description,
            "Expands presentation viewport. The bottom touchscreen remains native and clickable.");
        copy_text(output->group, "Display enhancements");
        copy_text(output->status,
                  state->adaptive_widescreen ? "Enabled" : "Disabled");
        output->enabled = state->adaptive_widescreen ? 1 : 0;
        return 1;
    }
    if (index == 1) {
        copy_text(output->id, "lock-60fps");
        copy_text(output->package_id, "nsmb-lock-60fps");
        copy_text(output->package_version, "0.1.0");
        copy_text(output->package_name, "NSMB 60 FPS Limiter");
        copy_text(output->name, "Lock 60 FPS");
        copy_text(output->author, "ndsrecomp");
        copy_text(
            output->description,
            "Locks framerate strictly to hardware DS speed (59.826 Hz / 60 FPS). "
            "Prevents high-refresh-rate monitors (120Hz/144Hz+) from running gameplay too fast.");
        copy_text(output->group, "Display enhancements");
        copy_text(output->status,
                  state->lock_60fps ? "Enabled" : "Disabled");
        output->enabled = state->lock_60fps ? 1 : 0;
        return 1;
    }
    return 0;
}

int mod_feature_option_get(void*, const char*, const char*, int,
                           RecompLauncherCModOption*) {
    return 0;
}

int mod_feature_enable(void* context, const char* package_id,
                       const char* feature_id, int enabled) {
    if (!context || !package_id || !feature_id) return 0;
    auto* state = static_cast<ModState*>(context);
    if (std::strcmp(feature_id, "adaptive-widescreen") == 0) {
        state->adaptive_widescreen = (enabled != 0);
        save_mod_state(*state);
        return 1;
    }
    if (std::strcmp(feature_id, "lock-60fps") == 0) {
        state->lock_60fps = (enabled != 0);
        save_mod_state(*state);
        return 1;
    }
    return 0;
}

int mod_feature_set_option(void*, const char*, const char*, const char*,
                           const char*) {
    return 0;
}

int mod_commit(void* context, const char*) {
    if (!context) return 0;
    auto* state = static_cast<ModState*>(context);
    save_mod_state(*state);
    state->error.clear();
    return 1;
}

const char* mod_last_error(void* context) {
    return context ? static_cast<ModState*>(context)->error.c_str()
                   : "Missing mod state.";
}

RecompLauncherCModProvider make_mod_provider(ModState* state) {
    RecompLauncherCModProvider provider{};
    provider.ctx = state;
    provider.commit = mod_commit;
    provider.last_error = mod_last_error;
    provider.feature_count = mod_feature_count;
    provider.feature_get = mod_feature_get;
    provider.feature_option_get = mod_feature_option_get;
    provider.feature_enable = mod_feature_enable;
    provider.feature_set_option = mod_feature_set_option;
    provider.archive_extension = ".ndsmod";
    provider.archive_description = "Nintendo DS mod package";
    return provider;
}

std::wstring quote(const fs::path& value) {
    return L"\"" + value.wstring() + L"\"";
}

bool launch_runner(const fs::path& game_dir, const std::string& rom_path,
                   int display_layout, bool adaptive,
                   int supersampling, int internal_resolution,
                   int antialiasing, int renderer, bool mod_lock_60fps) {
    const fs::path runner = game_dir / "New Super Mario Bros DS Decomp Runner.exe";
    const fs::path config = game_dir / "game.toml";
    const fs::path bios = game_dir / "bios";
    const fs::path save_dir = game_dir / "saves";
    const fs::path save = save_dir / "nsmb_usa.sav";

    if (!fs::is_regular_file(runner) || !fs::is_regular_file(config)) {
        MessageBoxW(nullptr,
            L"The release is incomplete: New Super Mario Bros DS Decomp Runner.exe or game.toml is "
            L"missing in this directory.",
            L"New Super Mario Bros DS Decomp", MB_OK | MB_ICONERROR);
        return false;
    }

    std::error_code ec;
    fs::create_directories(bios, ec);
    fs::create_directories(save_dir, ec);

    const bool top_only = (display_layout == 4);
    const bool separate = !top_only &&
        (display_layout == 0 || display_layout == 2 || adaptive);
    const bool layout_lock_60fps =
        (display_layout == 0 || display_layout == 1 || top_only);
    const bool lock_60fps = layout_lock_60fps || mod_lock_60fps;

    const bool no_dumps_mode = true;

    std::wstring command =
        quote(runner) + L" " + quote(bios) +
        L" --interactive --rom " + quote(fs::path(rom_path)) +
        L" --save-path " + quote(save) +
        L" --config " + quote(config) +
        L" --screen-layout " +
        (top_only ? L"top-only" : (separate ? L"separate" : L"stacked")) +
        L" --adaptive-widescreen " +
        (adaptive ? L"top" : L"none") +
        L" --supersampling " + std::to_wstring(supersampling) +
        L" --internal-resolution " + std::to_wstring(internal_resolution) +
        L" --texture-upscale 4" +
        L" --antialiasing " + std::to_wstring(antialiasing) +
        L" --startup-mode automatic";
    if (lock_60fps)
        command += L" --fps-limit 60";
    else
        command += L" --fps-limit 0";
    if (no_dumps_mode)
        command += L" --freebios --generated-firmware --boot direct";

    wchar_t old_path[32768]{};
    GetEnvironmentVariableW(L"PATH", old_path,
                            static_cast<DWORD>(std::size(old_path)));
    // Resolve the copied UCRT64 runtime DLLs from the game directory first.
    // Do not hard-code a developer's C:\\msys64\\mingw64 installation.
    const std::wstring path =
        game_dir.wstring() + L";" + std::wstring(old_path);
    SetEnvironmentVariableW(L"PATH", path.c_str());
    static constexpr const wchar_t* kRendererPolicies[] = {
        L"auto", L"soft", L"compute",
    };
    const int renderer_index =
        renderer >= 0 && renderer < static_cast<int>(
            std::size(kRendererPolicies)) ? renderer : 0;
    const DWORD old_renderer_size =
        GetEnvironmentVariableW(L"NDS_3D_RENDERER", nullptr, 0);
    std::wstring old_renderer;
    if (old_renderer_size != 0) {
        old_renderer.resize(old_renderer_size);
        GetEnvironmentVariableW(L"NDS_3D_RENDERER",
                                old_renderer.data(), old_renderer_size);
        old_renderer.resize(old_renderer_size - 1u);
    }
    SetEnvironmentVariableW(
        L"NDS_3D_RENDERER", kRendererPolicies[renderer_index]);

    // The launcher is a GUI-subsystem process, so runner stderr was previously
    // discarded by CREATE_NO_WINDOW. Capture it beside the game files and wait
    // for the runner's exit code; otherwise a fast startup failure looks like a
    // blank window that simply disappears.
    const fs::path runtime_log = game_dir / "NSMB-DS-Remastered-runtime.log";
    SECURITY_ATTRIBUTES security{};
    security.nLength = sizeof(security);
    security.bInheritHandle = TRUE;
    HANDLE log_handle = CreateFileW(
        runtime_log.wstring().c_str(), FILE_APPEND_DATA,
        FILE_SHARE_READ | FILE_SHARE_WRITE, &security, OPEN_ALWAYS,
        FILE_ATTRIBUTE_NORMAL, nullptr);
    if (log_handle == INVALID_HANDLE_VALUE) {
        MessageBoxW(nullptr,
            L"Could not create NSMB-DS-Remastered-runtime.log in the game folder. "
            L"Check that the folder is writable.",
            L"New Super Mario Bros DS Decomp", MB_OK | MB_ICONERROR);
        SetEnvironmentVariableW(
            L"NDS_3D_RENDERER",
            old_renderer_size != 0 ? old_renderer.c_str() : nullptr);
        return false;
    }

    const std::string log_header =
        "NSMB DS Remastered runner log\r\n" +
        std::string("Game directory: ") + game_dir.string() + "\r\n" +
        std::string("ROM: ") + rom_path + "\r\n";
    DWORD written = 0;
    WriteFile(log_handle, log_header.data(),
              static_cast<DWORD>(log_header.size()), &written, nullptr);
    FlushFileBuffers(log_handle);

    HANDLE null_input = CreateFileW(
        L"NUL", GENERIC_READ, FILE_SHARE_READ | FILE_SHARE_WRITE,
        &security, OPEN_EXISTING, FILE_ATTRIBUTE_NORMAL, nullptr);

    STARTUPINFOW startup{};
    startup.cb = sizeof(startup);
    startup.dwFlags = STARTF_USESTDHANDLES;
    startup.hStdInput = null_input != INVALID_HANDLE_VALUE
        ? null_input : GetStdHandle(STD_INPUT_HANDLE);
    startup.hStdOutput = log_handle;
    startup.hStdError = log_handle;
    PROCESS_INFORMATION process{};
    const BOOL ok = CreateProcessW(
        runner.wstring().c_str(), command.data(), nullptr, nullptr, TRUE,
        CREATE_NO_WINDOW, nullptr, game_dir.wstring().c_str(),
        &startup, &process);
    SetEnvironmentVariableW(
        L"NDS_3D_RENDERER",
        old_renderer_size != 0 ? old_renderer.c_str() : nullptr);
    if (null_input != INVALID_HANDLE_VALUE) CloseHandle(null_input);
    if (!ok) {
        const DWORD error = GetLastError();
        const std::string message =
            "CreateProcessW failed with Windows error " +
            std::to_string(static_cast<unsigned long>(error)) + "\r\n";
        WriteFile(log_handle, message.data(),
                  static_cast<DWORD>(message.size()), &written, nullptr);
        FlushFileBuffers(log_handle);
        CloseHandle(log_handle);
        MessageBoxW(nullptr,
            (L"The native runner could not be started. Details: " +
             runtime_log.wstring()).c_str(),
            L"New Super Mario Bros DS Decomp", MB_OK | MB_ICONERROR);
        return false;
    }

    CloseHandle(process.hThread);
    const DWORD wait_result = WaitForSingleObject(process.hProcess, INFINITE);
    DWORD exit_code = static_cast<DWORD>(-1);
    if (wait_result == WAIT_OBJECT_0)
        GetExitCodeProcess(process.hProcess, &exit_code);
    CloseHandle(process.hProcess);

    const std::string exit_message =
        "Runner wait result: " + std::to_string(wait_result) +
        ", exit code: " + std::to_string(exit_code) + "\r\n";
    WriteFile(log_handle, exit_message.data(),
              static_cast<DWORD>(exit_message.size()), &written, nullptr);
    FlushFileBuffers(log_handle);
    CloseHandle(log_handle);

    if (wait_result != WAIT_OBJECT_0 || exit_code != 0) {
        const std::wstring message =
            L"The native runner stopped with exit code " +
            std::to_wstring(exit_code) +
            L".\n\nOpen this diagnostic file for the exact error:\n" +
            runtime_log.wstring();
        MessageBoxW(nullptr, message.c_str(),
                    L"New Super Mario Bros DS Decomp",
                    MB_OK | MB_ICONERROR);
        return false;
    }
    return true;
}

}  // namespace

int main(int argc, char** argv) {
    RecompLauncherCSettings settings{};
    settings.output_method = 2;
    settings.window_scale = 3;
    settings.enable_audio = 1;
    settings.audio_freq = 32768;
    settings.volume = 100;
    settings.player_src[0] = 2;
    settings.supersampling = 1;
    settings.internal_resolution = 8;
    settings.antialiasing = 0;
    settings.display_layout = 4;
    settings.renderer = 2;  // OpenGL 4.3 compute is required for the 8x internal raster.

    static const char* const sha1[] = { kKnownSha1 };
    static const char* const display_layouts[] = {
        "Separate windows (60 FPS)",
        "Stacked window (60 FPS)",
        "Separate windows (Unlocked)",
        "Stacked window (Unlocked)",
        "Top screen only (60 FPS)",
    };
    static const char* const renderers[] = {
        "Automatic (OpenGL preferred)",
        "Software",
        "OpenGL 4.3",
    };

    wchar_t exe_path_buf[MAX_PATH]{};
    GetModuleFileNameW(nullptr, exe_path_buf, MAX_PATH);
    const fs::path exe_dir = fs::path(exe_path_buf).parent_path();
    // Keep launcher and runner diagnostics together. SDL/OpenGL initialization
    // happens inside recomp-ui before a runner process exists; without this log
    // its stderr was invisible in the WIN32 GUI executable.
    const fs::path runtime_log = exe_dir / "NSMB-DS-Remastered-runtime.log";
    if (!std::freopen(runtime_log.string().c_str(), "w", stderr)) {
        MessageBoxW(nullptr,
            L"Could not create NSMB-DS-Remastered-runtime.log. Check that the game folder is writable.",
            L"New Super Mario Bros DS Decomp", MB_OK | MB_ICONERROR);
    } else {
        std::setvbuf(stderr, nullptr, _IONBF, 0);
        std::fprintf(stderr, "NSMB DS Remastered launcher startup\n");
        std::fprintf(stderr, "Executable directory: %s\n", exe_dir.string().c_str());
    }

    ModState mod_state{};
    mod_state.state_path = exe_dir / "nsmb_mods.ini";
    load_mod_state(mod_state);
    RecompLauncherCModProvider mod_provider = make_mod_provider(&mod_state);

    RecompLauncherCGameInfo game{};
    launcher_profile_apply("nds", &game);
    game.name = "New Super Mario Bros DS Decomp";
    game.region = "USA";
    game.known_sha1_hex = sha1;
    game.num_known_sha1 = std::size(sha1);
    game.lock_device = 0;
    game.hide_rebind = 0;
    game.boxart_path = "assets/img/boxart.tga";
    game.has_internal_resolution = 1;
    game.display_layout_labels = display_layouts;
    game.num_display_layouts = std::size(display_layouts);
    game.has_renderer = 1;
    game.renderer_labels = renderers;
    game.num_renderers = std::size(renderers);
    game.has_vsync = 1;
    game.mods = &mod_provider;

    const fs::path default_rom = exe_dir / "New Super Mario Bros. (USA).nds";
    char selected_rom[1024]{};
    std::fprintf(stderr, "[launcher] opening recomp-ui window\n");
    const int result = recomp_launcher_run_window(
        "New Super Mario Bros DS Decomp", &settings, &game,
        exe_dir.string().c_str(), default_rom.string().c_str(),
        selected_rom, sizeof(selected_rom));
    std::fprintf(stderr, "[launcher] recomp-ui returned result=%d, selected_rom=%s\n",
                 result, selected_rom);
    if (result == 1) {
        std::fprintf(stderr, "[launcher] user closed the launcher\n");
        return 0;
    }
    if (result == 2) {
        std::fprintf(stderr, "[launcher] recomp-ui unavailable: SDL3/OpenGL initialization failed\n");
        const std::wstring message =
            L"The launcher could not initialize its SDL3/OpenGL window.\n\n"
            L"Open this diagnostic file for the exact SDL error:\n" +
            runtime_log.wstring();
        MessageBoxW(nullptr, message.c_str(),
                    L"New Super Mario Bros DS Decomp",
                    MB_OK | MB_ICONERROR);
        return 2;
    }
    std::fprintf(stderr, "[launcher] launching native runner\n");
    return launch_runner(exe_dir, selected_rom, settings.display_layout,
                         mod_state.adaptive_widescreen,
                         settings.supersampling, settings.internal_resolution,
                         settings.antialiasing, settings.renderer,
                         mod_state.lock_60fps) ? 0 : 1;
}
