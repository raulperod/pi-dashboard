# Pone un icono de esta carpeta en un programa de Windows ya compilado y revisa que haya quedado.
# Lo usan las dos versiones: ni Go ni Blood 0.0.21 traen cómo hacerlo al compilar.
param([Parameter(Mandatory)][string]$Programa, [Parameter(Mandatory)][ValidateSet('go', 'blood')][string]$Version)
$ErrorActionPreference = 'Stop'
Add-Type -TypeDefinition @'
using System;
using System.ComponentModel;
using System.IO;
using System.Runtime.InteropServices;

public static class Icono {
    [DllImport("kernel32", SetLastError = true, CharSet = CharSet.Unicode)] static extern IntPtr BeginUpdateResource(string archivo, bool borrar);
    [DllImport("kernel32", SetLastError = true, CharSet = CharSet.Unicode)] static extern bool UpdateResource(IntPtr h, IntPtr tipo, IntPtr nombre, ushort idioma, byte[] datos, int largo);
    [DllImport("kernel32", SetLastError = true, CharSet = CharSet.Unicode)] static extern bool EndUpdateResource(IntPtr h, bool descartar);
    [DllImport("user32", SetLastError = true, CharSet = CharSet.Unicode)] static extern uint PrivateExtractIcons(string archivo, int cual, int ancho, int alto, IntPtr[] iconos, uint[] ids, uint cuantos, uint opciones);
    [DllImport("user32")] static extern bool DestroyIcon(IntPtr h);
    static readonly IntPtr IMAGEN = (IntPtr)3, GRUPO = (IntPtr)14, PRIMERO = (IntPtr)1;

    // El .ico dice dónde empieza cada imagen; el recurso, en su lugar, lleva el número de cada una.
    public static int Poner(string programa, string ico) {
        byte[] b = File.ReadAllBytes(ico);
        int n = BitConverter.ToUInt16(b, 4);
        var grupo = new MemoryStream();
        grupo.Write(b, 0, 6);
        IntPtr h = BeginUpdateResource(programa, false);
        if (h == IntPtr.Zero) throw new Win32Exception();
        bool listo = false;
        try {
            for (int i = 0; i < n; i++) {
                int e = 6 + 16 * i, largo = BitConverter.ToInt32(b, e + 8), inicio = BitConverter.ToInt32(b, e + 12);
                var imagen = new byte[largo];
                Array.Copy(b, inicio, imagen, 0, largo);
                if (!UpdateResource(h, IMAGEN, (IntPtr)(i + 1), 0, imagen, largo)) throw new Win32Exception();
                grupo.Write(b, e, 12);
                grupo.Write(BitConverter.GetBytes((ushort)(i + 1)), 0, 2);
            }
            byte[] g = grupo.ToArray();
            if (!UpdateResource(h, GRUPO, PRIMERO, 0, g, g.Length)) throw new Win32Exception();
            listo = true;
        } finally {
            if (!EndUpdateResource(h, !listo) && listo) throw new Win32Exception();
        }
        return n;
    }

    public static bool Tiene(string programa) {
        var iconos = new IntPtr[1];
        uint r = PrivateExtractIcons(programa, 0, 48, 48, iconos, new uint[1], 1, 0);
        if (iconos[0] != IntPtr.Zero) DestroyIcon(iconos[0]);
        return r == 1 && iconos[0] != IntPtr.Zero;
    }
}
'@
$ruta = (Resolve-Path $Programa).ProviderPath
$n = [Icono]::Poner($ruta, (Join-Path $PSScriptRoot "$Version.ico"))
if (-not [Icono]::Tiene($ruta)) { throw "El icono no quedó en $ruta" }
Write-Output "Icono puesto en $(Split-Path $ruta -Leaf): $n medidas"
