# Compila la ventana en blood\salida\PiDashboard-Blood.exe.
# Blood 0.0.21 solo genera programas de consola y no acepta la opción del enlazador que lo
# cambia, así que el tipo se corrige después con llvm-objcopy.
$ErrorActionPreference = 'Stop'
$blood = "$env:USERPROFILE\.blood\0.0.21\bin\blood.exe"
$objcopy = "$env:ProgramFiles\LLVM\bin\llvm-objcopy.exe"
Push-Location (Split-Path $PSScriptRoot)
try {
    New-Item -ItemType Directory -Force salida | Out-Null
    & $blood build pd_ventana.main --release -o salida\PiDashboard-Blood.exe
    if ($LASTEXITCODE) { throw "blood build terminó con código $LASTEXITCODE" }
    & $objcopy --subsystem=windows salida\PiDashboard-Blood.exe
    if ($LASTEXITCODE) { throw "llvm-objcopy terminó con código $LASTEXITCODE" }
    & "$PSScriptRoot\..\..\comun\icono\poner.ps1" salida\PiDashboard-Blood.exe blood
} finally { Pop-Location }
