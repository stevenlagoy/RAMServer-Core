# Build Raylib and its bundled GLFW together, rather than using an installed
# Raylib archive which may have been compiled against an external GLFW DLL.
if(CMAKE_VERSION VERSION_LESS 3.22)
  message(FATAL_ERROR "Static GUI builds require CMake 3.22 or newer (Raylib 6.2).")
endif()
# The original application only enables CXX; Raylib also compiles C.
# Keep both languages on the same compiler/runtime installation.
if(NOT CMAKE_C_COMPILER)
  find_program(RAM_CLANG_C NAMES clang HINTS "${_ram_tool_bin}" NO_DEFAULT_PATH REQUIRED)
  set(CMAKE_C_COMPILER "${RAM_CLANG_C}" CACHE FILEPATH "CLANG64 C compiler")
endif()
include(FetchContent)
if(POLICY CMP0135)
  cmake_policy(SET CMP0135 NEW)
endif()
set(BUILD_SHARED_LIBS OFF CACHE BOOL "Build static libraries" FORCE)
set(BUILD_EXAMPLES OFF CACHE BOOL "Do not build Raylib examples" FORCE)
set(USE_EXTERNAL_GLFW OFF CACHE STRING "Use Raylib's bundled GLFW" FORCE)
set(PLATFORM Desktop CACHE STRING "Raylib platform" FORCE)
# Pinned official archive; SHA256 matches the MSYS2 6.2 package source recipe.
FetchContent_Declare(raylib
  URL https://github.com/raysan5/raylib/archive/6.2/raylib-6.2.tar.gz
  URL_HASH SHA256=df7a13129b1bec9e73a6962efff170beba310ee6eab8f94cd000b7316b4db5ee)
FetchContent_MakeAvailable(raylib)
