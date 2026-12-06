# Static release mode for MSYS2 CLANG64 (MinGW/LLVM). Keep this in a separate
# build directory from the normal development build.
if(NOT WIN32 OR NOT MINGW OR NOT CMAKE_CXX_COMPILER_ID MATCHES "Clang")
  message(FATAL_ERROR "STATIC_LINKING is supported with MSYS2 CLANG64 on Windows. Use -DSTATIC_LINKING=OFF elsewhere.")
endif()
get_filename_component(_ram_tool_bin "${CMAKE_CXX_COMPILER}" DIRECTORY)
get_filename_component(_ram_tool_prefix "${_ram_tool_bin}" DIRECTORY)
find_program(RAM_PKGCONF NAMES pkgconf pkg-config HINTS "${_ram_tool_bin}" NO_DEFAULT_PATH REQUIRED)
find_program(RAM_LLVM_OBJDUMP NAMES llvm-objdump HINTS "${_ram_tool_bin}" NO_DEFAULT_PATH REQUIRED)
set(BUILD_SHARED_LIBS OFF CACHE BOOL "Build static project libraries" FORCE)
# The Clang driver selects the static C++ runtime, unwinder and compiler runtime.
# Native Windows system APIs still link through their normal import libraries.
add_link_options(-static)

# MSYS2 uses pkgconf's Cflags.private for static-library consumers. CMake's
# installed protobuf targets can instead hard-code DLL import libraries.
function(ram_static_package target)
  foreach(_kind IN ITEMS cflags libs)
    execute_process(COMMAND "${RAM_PKGCONF}" --static --${_kind} ${ARGN}
      RESULT_VARIABLE _result OUTPUT_VARIABLE _output ERROR_VARIABLE _error
      OUTPUT_STRIP_TRAILING_WHITESPACE)
    if(NOT _result STREQUAL "0")
      message(FATAL_ERROR "Static ${target}: pkgconf --static --${_kind} ${ARGN} failed: ${_error}")
    endif()
    separate_arguments(_${_kind} UNIX_COMMAND "${_output}")
  endforeach()
  # Prefer explicit static archives where they are installed. Keep the order
  # emitted by pkgconf, including transitive libraries and system link flags.
  set(_resolved)
  foreach(_arg IN LISTS _libs)
    if(_arg MATCHES "^-l([^:]+)$")
      set(_archive "${_ram_tool_prefix}/lib/lib${CMAKE_MATCH_1}.a")
      if(EXISTS "${_archive}")
        list(APPEND _resolved "${_archive}")
        continue()
      endif()
    endif()
    if(_arg MATCHES "\\.dll\\.a$" OR _arg MATCHES "^-l.*_dll$")
      message(FATAL_ERROR "Static ${target}: unexpected DLL import library ${_arg}")
    endif()
    list(APPEND _resolved "${_arg}")
  endforeach()
  add_library(${target} INTERFACE)
  if(_cflags)
    target_compile_options(${target} INTERFACE ${_cflags})
  endif()
  target_link_libraries(${target} INTERFACE ${_resolved})
  message(STATUS "Static ${target}: ${ARGN}")
endfunction()

function(ram_static_protobuf_setup)
  # zlib is explicit because some protobuf.pc versions omit its private dependency.
  ram_static_package(ram_static_protobuf protobuf zlib)
  # In addition to pkgconf's private flags, ensure generated code and consumers
  # do not use Windows DLL import declarations for the static libraries.
  target_compile_options(ram_static_protobuf INTERFACE -UPROTOBUF_USE_DLLS -UABSL_CONSUME_DLL)
  find_program(RAM_PROTOC NAMES protoc HINTS "${_ram_tool_bin}" NO_DEFAULT_PATH REQUIRED)
  add_executable(protobuf::protoc IMPORTED GLOBAL)
  set_target_properties(protobuf::protoc PROPERTIES IMPORTED_LOCATION "${RAM_PROTOC}")
endfunction()

function(ram_verify_portable target)
  # A separate ALL target reruns the audit even if the executable is already built.
  add_custom_target(verify_${target}_portable ALL
    COMMAND "${CMAKE_COMMAND}" "-DOBJDUMP=${RAM_LLVM_OBJDUMP}" "-DEXE=$<TARGET_FILE:${target}>"
      -P "${CMAKE_CURRENT_SOURCE_DIR}/cmake/VerifyWindowsImports.cmake"
    DEPENDS ${target} VERBATIM)
endfunction()
