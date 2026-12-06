cmake_minimum_required(VERSION 3.20)
# Fail closed if a Windows release still imports a non-system DLL. This checks
# the PE import table, not libraries dynamically loaded by the OS or application.
if(NOT DEFINED EXE OR NOT EXISTS "${EXE}" OR NOT DEFINED OBJDUMP)
  message(FATAL_ERROR "Usage: cmake -DEXE=<Windows executable> -DOBJDUMP=<llvm-objdump> -P VerifyWindowsImports.cmake")
endif()
execute_process(COMMAND "${OBJDUMP}" -p "${EXE}"
  RESULT_VARIABLE _result OUTPUT_VARIABLE _output ERROR_VARIABLE _error)
if(NOT _result STREQUAL "0")
  message(FATAL_ERROR "Cannot inspect ${EXE}: ${_error}")
endif()
string(TOLOWER "${_output}" _output)
string(REGEX MATCHALL "dll name:[ \t]*[^ \t\r\n]+" _imports "${_output}")
if(NOT _imports)
  message(FATAL_ERROR "No PE DLL imports found in ${EXE}; cannot verify the executable")
endif()
# Standard Windows 10/11 user-mode DLLs and API-set contracts. Extend this list
# deliberately if a future Windows SDK or dependency uses another OS component.
set(_system_dlls
  advapi32.dll bcrypt.dll bcryptprimitives.dll cabinet.dll cfgmgr32.dll clbcatq.dll
  comctl32.dll comdlg32.dll crypt32.dll cryptbase.dll cryptnet.dll cryptsp.dll
  d3d9.dll d3d11.dll d3d12.dll d3dcompiler_47.dll dbghelp.dll dinput8.dll dnsapi.dll
  dwmapi.dll dxgi.dll gdi32.dll gdi32full.dll hid.dll imm32.dll iphlpapi.dll
  kernel32.dll kernelbase.dll mpr.dll msvcrt.dll mswsock.dll ncrypt.dll netapi32.dll
  normaliz.dll ntdll.dll ole32.dll oleaut32.dll opengl32.dll powrprof.dll propsys.dll
  psapi.dll rpcrt4.dll secur32.dll setupapi.dll shcore.dll shell32.dll shlwapi.dll
  ucrtbase.dll user32.dll userenv.dll usp10.dll uxtheme.dll version.dll winhttp.dll
  wininet.dll winmm.dll winspool.drv wintrust.dll wldap32.dll ws2_32.dll wtsapi32.dll)
set(_dlls)
set(_unexpected)
foreach(_import IN LISTS _imports)
  string(REGEX REPLACE "^dll name:[ \t]*" "" _dll "${_import}")
  list(APPEND _dlls "${_dll}")
  if(NOT _dll IN_LIST _system_dlls AND NOT _dll MATCHES "^(api|ext)-ms-win-[a-z0-9-]+\\.dll$")
    list(APPEND _unexpected "${_dll}")
  endif()
endforeach()
list(REMOVE_DUPLICATES _dlls)
message(STATUS "${EXE} imports: ${_dlls}")
if(_unexpected)
  list(REMOVE_DUPLICATES _unexpected)
  message(FATAL_ERROR "Non-system DLL dependencies remain: ${_unexpected}. Do not distribute this executable alone.")
endif()
message(STATUS "Portable import check passed (Windows system DLLs only).")
