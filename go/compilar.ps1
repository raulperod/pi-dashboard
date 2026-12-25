# Compila el agente para la Pi y, si ya existe, la ventana para Windows. Deja todo en salida\,
# y en salida\instalar\ lo que se copia a la Pi.
$ErrorActionPreference = 'Stop'
$variables = 'GOOS', 'GOARCH', 'CGO_ENABLED'
$antes = @{}
foreach ($v in $variables) { $antes[$v] = [Environment]::GetEnvironmentVariable($v) }

function Invoke-Compilar($sistema, $equipo, $salida, $paquete, $opciones) {
    $env:GOOS = $sistema
    $env:GOARCH = $equipo
    $env:CGO_ENABLED = '0'
    & go build -trimpath -ldflags $opciones -o $salida $paquete
    if ($LASTEXITCODE -ne 0) { throw "No se pudo compilar $paquete" }
    $archivo = Get-Item $salida
    Write-Output ('{0}  {1:N1} MB' -f $archivo.Name, ($archivo.Length / 1MB))
}

Push-Location $PSScriptRoot
try {
    Invoke-Compilar 'linux' 'arm64' 'salida\pi-dashboard-go' './cmd/agente' '-s -w'
    # Lo que se copia a la Pi para instalarlo.
    New-Item -ItemType Directory -Force 'salida\instalar' | Out-Null
    Copy-Item -Destination 'salida\instalar' -Path 'salida\pi-dashboard-go', '..\comun\inventario\inventario.sh',
        '..\comun\inventario\pi-dashboard-inventario.service', '..\comun\instalacion\instalar.sh', '..\comun\instalacion\desinstalar.sh',
        '..\comun\instalacion\pi-dashboard-go.service', '..\comun\instalacion\proyectos.json'
    foreach ($f in Get-ChildItem 'salida\instalar' -Include '*.sh', '*.service', '*.json' -Recurse) {
        if ([IO.File]::ReadAllText($f.FullName).Contains("`r")) { throw "$($f.Name) tiene finales de linea de Windows; en la Pi no funciona" }
    }
    if (Test-Path 'cmd\ventana') {
        Invoke-Compilar 'windows' 'amd64' 'salida\PiDashboard-Go.exe' './cmd/ventana' '-H windowsgui -s -w'
        & '..\comun\icono\poner.ps1' 'salida\PiDashboard-Go.exe' 'go'
    }
} finally {
    foreach ($v in $variables) { [Environment]::SetEnvironmentVariable($v, $antes[$v]) }
    Pop-Location
}
