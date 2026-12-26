# Preparer-carte-SD.ps1 : prepare depuis Windows la carte microSD d'une camera Qiara pour OpenQIARA Claude V20.
# La carte Qiara n'a que des partitions Linux (ext4), que Windows ne sait pas ecrire : le lecteur de carte est confie
# a WSL par usbipd-win (wsl --mount n'accepte pas les lecteurs de carte ni les cles USB), puis WSL execute
# preparer-carte-sd.sh, le meme outil que sous Linux et macOS.
#
# Prerequis : Windows 11 (ou Windows 10 22H2) avec WSL 2 a jour (wsl --update ; noyau 6.6 ou plus, qui contient le
#             pilote de stockage USB) et une distribution (wsl --install -d Ubuntu) ;
#             usbipd-win (winget install --exact dorssel.usbipd-win) ;
#             un lecteur de carte USB (les lecteurs integres relies en PCIe, et certains lecteurs Realtek, ne passent
#             pas dans WSL : utiliser alors un lecteur USB externe) ;
#             PowerShell lance « en tant qu'administrateur » (usbipd bind l'exige).
# Usage :     .\Preparer-carte-SD.ps1 [-BusId 2-3] [-Configuration .\configuration.txt] [-Essai]
#             Sans -BusId, la liste des peripheriques USB est affichee et le numero (BUSID) du lecteur est demande.
#             -Diagnostic    voyant rouge ou camera introuvable : lit le journal de la carte et explique, sans rien ecrire ;
#             -CorrigerWifi  change seulement le nom et le mot de passe du Wi-Fi d'une carte deja preparee.
param(
  [string]$BusId = '',
  [string]$Configuration = (Join-Path $PSScriptRoot 'configuration.txt'),
  [switch]$Essai,
  [switch]$Diagnostic,
  [switch]$CorrigerWifi
)
$ErrorActionPreference = 'Stop'
# sortie de wsl.exe (wslpath, lsblk) en UTF-8 : sans cela, un dossier utilisateur accentue est deforme
[Console]::OutputEncoding = [Text.Encoding]::UTF8
$OutputEncoding = [Text.Encoding]::UTF8
function Arret($m) { Write-Host "ERREUR : $m" -ForegroundColor Red; exit 1 }
if ($Diagnostic -and $CorrigerWifi) { Arret "choisir -Diagnostic ou -CorrigerWifi, pas les deux" }

# Reseaux Wi-Fi captes par ce PC : « nom en hexadecimal » « frequence en MHz », un par point d'acces. L'interface WLAN de
# Windows est lue directement : la sortie de « netsh wlan » change avec la langue et deforme les noms accentues.
# Aucun reseau (PC sans Wi-Fi, Wi-Fi coupe, ou localisation refusee par Windows 11) : liste vide, l'installation continue.
$codeWlan = @'
using System; using System.Collections.Generic; using System.Runtime.InteropServices; using System.Text;
public static class OqcWlan {
  [DllImport("wlanapi.dll")] static extern int WlanOpenHandle(int v, IntPtr r, out int nv, out IntPtr h);
  [DllImport("wlanapi.dll")] static extern int WlanCloseHandle(IntPtr h, IntPtr r);
  [DllImport("wlanapi.dll")] static extern int WlanEnumInterfaces(IntPtr h, IntPtr r, out IntPtr l);
  [DllImport("wlanapi.dll")] static extern int WlanScan(IntPtr h, ref Guid g, IntPtr s, IntPtr ie, IntPtr r);
  [DllImport("wlanapi.dll")] static extern int WlanGetNetworkBssList(IntPtr h, ref Guid g, IntPtr ssid, int type, bool sec, IntPtr r, out IntPtr l);
  [DllImport("wlanapi.dll")] static extern void WlanFreeMemory(IntPtr p);
  public static int Interfaces = 0, Erreur = 0;
  public static string[] Lire(int attente) {
    var res = new List<string>(); int nv; IntPtr h;
    Erreur = WlanOpenHandle(2, IntPtr.Zero, out nv, out h); if (Erreur != 0) return res.ToArray();
    try {
      IntPtr l; Erreur = WlanEnumInterfaces(h, IntPtr.Zero, out l); if (Erreur != 0) return res.ToArray();
      Interfaces = Marshal.ReadInt32(l, 0); var gs = new Guid[Interfaces];
      for (int i = 0; i < Interfaces; i++) {           // WLAN_INTERFACE_INFO : 532 octets, a partir de l'octet 8
        gs[i] = (Guid)Marshal.PtrToStructure(new IntPtr(l.ToInt64() + 8 + 532L * i), typeof(Guid));
        WlanScan(h, ref gs[i], IntPtr.Zero, IntPtr.Zero, IntPtr.Zero);
      }
      WlanFreeMemory(l);
      if (Interfaces > 0) System.Threading.Thread.Sleep(attente);
      for (int i = 0; i < Interfaces; i++) {
        IntPtr b; int e = WlanGetNetworkBssList(h, ref gs[i], IntPtr.Zero, 3, false, IntPtr.Zero, out b);
        if (e != 0) { Erreur = e; continue; }
        int n = Marshal.ReadInt32(b, 4);
        for (int k = 0; k < n; k++) {                  // WLAN_BSS_ENTRY : 360 octets ; nom a 0, frequence en kHz a 92
          long p = b.ToInt64() + 8 + 360L * k; int t = Marshal.ReadInt32(new IntPtr(p)); if (t < 1 || t > 32) continue;
          var s = new StringBuilder(); for (int j = 0; j < t; j++) s.Append(Marshal.ReadByte(new IntPtr(p + 4 + j)).ToString("x2"));
          res.Add(s + " " + (Marshal.ReadInt32(new IntPtr(p + 92)) / 1000));
        }
        WlanFreeMemory(b);
      }
    } finally { WlanCloseHandle(h, IntPtr.Zero); }
    return res.ToArray();
  }
}
'@
function Reseaux-Wifi {
  try {
    if (-not ('OqcWlan' -as [type])) { Add-Type -TypeDefinition $codeWlan -Language CSharp }
    $l = @([OqcWlan]::Lire(4000))
    if ($l.Count -eq 0 -and [OqcWlan]::Erreur -eq 5) {
      Write-Host "Windows refuse la liste des reseaux Wi-Fi. Pour controler le nom du Wi-Fi : Parametres, Confidentialite et securite, Localisation, l'activer, puis relancer. L'installation continue sans ce controle."
    }
    return $l
  } catch { return @() }   # service Wi-Fi absent (Windows sans carte Wi-Fi) : pas de controle, pas d'erreur
}

# appel de wsl.exe dont on lit la sortie (fonction simple : les options passent telles quelles dans $args ;
# « -e » plutot que « -- », que PowerShell retire des arguments d'une fonction)
function Wsl-Texte { ((& wsl.exe @args) -replace "`0", '') }
# chemin Windows traduit pour WSL ; rend '' si wslpath ne rend rien (dossier sur un partage reseau ou un lecteur que WSL
# ne voit pas). L'appelant s'arrete alors avec Chemin-Refuse : avant, PowerShell affichait une erreur brute.
function Chemin-Wsl($chemin) {
  $r = Wsl-Texte -e wslpath -a ($chemin -replace '\\', '/') | Select-Object -First 1
  $r = "$r".Trim()
  if ($r.StartsWith('/')) { $r } else { '' }
}
function Chemin-Refuse($chemin) { "WSL ne sait pas lire ce chemin : $chemin. S'il est sur un partage reseau ou un lecteur amovible, copier le dossier du paquet et la cle SSH sur le disque C:, puis relancer" }

$admin = ([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)
if (-not $admin) { Arret "lancer PowerShell en tant qu'administrateur (usbipd bind l'exige)" }
# WSL vraiment installe : sur un Windows sans WSL, wsl.exe existe quand meme et propose l'installation en attendant une
# touche (60 s) ; on lit donc les distributions declarees (registre de l'utilisateur) sans lancer wsl.exe.
$distros = @(Get-ChildItem 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Lxss' -ErrorAction SilentlyContinue |
  ForEach-Object { (Get-ItemProperty -LiteralPath $_.PSPath -ErrorAction SilentlyContinue).DistributionName } | Where-Object { $_ })
if ($distros.Count -eq 0) { Arret "WSL ou sa distribution absent : « wsl --install -d Ubuntu », redemarrer, ouvrir Ubuntu une fois pour creer le compte, puis relancer" }
if (-not (Get-Command usbipd -ErrorAction SilentlyContinue)) { Arret "usbipd-win absent : « winget install --exact dorssel.usbipd-win », rouvrir PowerShell en administrateur, puis relancer" }
if (-not $Diagnostic -and -not (Test-Path -LiteralPath $Configuration)) { Arret "configuration introuvable : $Configuration" }

# la distribution WSL par defaut doit savoir lancer bash : celle de Docker Desktop ne le sait pas, et l'erreur qui
# suivait ne le disait pas
& wsl.exe -e bash -c true | Out-Null
if ($LASTEXITCODE -ne 0) { Arret "WSL ne repond pas, ou sa distribution par defaut n'a pas bash (cas de celle de Docker Desktop). Voir la liste : « wsl -l -v » ; mettre Ubuntu par defaut : « wsl --set-default Ubuntu » (pour l'installer : « wsl --install -d Ubuntu »), puis relancer" }

# --- noyau WSL : le pilote de stockage USB (usb-storage) est livre en module a partir du noyau 6.6
$noyau = ((Wsl-Texte -u root -e uname -r) | Select-Object -First 1).Trim()
if ($noyau -notmatch '^(\d+)\.(\d+)') { Arret "version du noyau WSL illisible ($noyau)" }
if ([int]$Matches[1] -lt 6 -or ([int]$Matches[1] -eq 6 -and [int]$Matches[2] -lt 6)) { Arret "noyau WSL $noyau trop ancien (pas de pilote de stockage USB) : « wsl --update », puis relancer" }

# --- choix du lecteur de carte
if (-not $BusId) {
  Write-Host "Peripheriques USB (le lecteur de carte s'appelle en general « Peripherique de stockage de masse USB », « USB Mass Storage Device », « Lecteur de carte » ou porte le nom du fabricant) :"
  usbipd list | Out-Host
  $BusId = (Read-Host "BUSID du lecteur de carte (par exemple 2-3)").Trim()
}
if ($BusId -notmatch '^\d+-\d+(\.\d+)*$') { Arret "BUSID invalide : $BusId (forme attendue : 2-3)" }
$ligne = (usbipd list) | Where-Object { $_ -match "^\s*$([regex]::Escape($BusId))\s" } | Select-Object -First 1
if (-not $ligne) { Arret "aucun peripherique USB avec le BUSID $BusId (voir « usbipd list »)" }
Write-Host "Lecteur choisi : $($ligne.Trim())"
# etat = derniere colonne (« Not shared », « Shared », « Shared (forced) », « Attached ») ; attention : -match ignore la
# casse, « Shared » seul trouverait aussi « Not shared » (defaut releve par le simulateur Windows)
$etatUsb = if ($ligne -match '(Not shared|Shared(\s*\(forced\))?|Attached)\s*$') { $Matches[1] } else { '' }
if ($etatUsb -eq 'Attached') { Arret "le peripherique $BusId est deja confie a WSL : « usbipd detach --busid $BusId », puis relancer" }
$dejaPartage = ($etatUsb -like 'Shared*')

# --- configuration : chemin de la cle publique traduit pour WSL (~ = le dossier de l'utilisateur Windows)
$ici = Chemin-Wsl $PSScriptRoot
if (-not $ici) { Arret (Chemin-Refuse $PSScriptRoot) }
$tmp = Join-Path $env:TEMP ("oqc-configuration-{0}.txt" -f $PID)
$tmpReseaux = Join-Path $env:TEMP ("oqc-reseaux-{0}.txt" -f $PID)
$confWsl = ''; $reseauxWsl = ''
# a partir d'ici, la copie de la configuration (elle contient les mots de passe) est effacee quoi qu'il arrive : erreur,
# Arret (exit) ou Ctrl-C ; le « finally » correspondant est a la toute fin du script
try {
if (-not $Diagnostic) {
  $lignes = Get-Content -LiteralPath $Configuration -Encoding UTF8
  $cleWsl = ''
  if (-not $CorrigerWifi) {   # la correction du Wi-Fi ne touche pas a la cle SSH deja posee sur la carte
    $cle = ($lignes | Where-Object { $_ -match '^\s*CLE_SSH_PUBLIQUE\s*=' } | Select-Object -Last 1) -replace '^\s*CLE_SSH_PUBLIQUE\s*=', ''
    $cle = "$cle".Trim().Trim('"').Trim("'")
    if (-not $cle) { Arret "CLE_SSH_PUBLIQUE vide dans $Configuration" }
    if ($cle.StartsWith('~')) { $cle = Join-Path $env:USERPROFILE $cle.Substring(1).TrimStart('/', '\') }
    if (-not (Test-Path -LiteralPath $cle)) { Arret "cle publique introuvable : $cle (creer une cle : ssh-keygen -t ed25519)" }
    $cleWsl = Chemin-Wsl $cle
    if (-not $cleWsl) { Arret (Chemin-Refuse $cle) }
  }
  $lignes | ForEach-Object { if ($_ -match '^\s*CLE_SSH_PUBLIQUE\s*=') { "CLE_SSH_PUBLIQUE=$cleWsl" } else { $_ } } | Set-Content -LiteralPath $tmp -Encoding UTF8
  $confWsl = Chemin-Wsl $tmp
  if (-not $confWsl) { Remove-Item -LiteralPath $tmp -ErrorAction SilentlyContinue; Arret (Chemin-Refuse $tmp) }
}
# --- reseaux captes par le PC, compares au nom saisi par preparer-carte-sd.sh
$reseaux = @(Reseaux-Wifi)
if ($reseaux.Count -gt 0) {
  [IO.File]::WriteAllLines($tmpReseaux, [string[]]$reseaux, (New-Object Text.UTF8Encoding($false)))
  $reseauxWsl = Chemin-Wsl $tmpReseaux
  if (-not $reseauxWsl) { Remove-Item -LiteralPath $tmp, $tmpReseaux -ErrorAction SilentlyContinue; Arret (Chemin-Refuse $tmpReseaux) }
}

# --- outils de la distribution (e2fsprogs), avant de confier le lecteur
& wsl.exe -u root -e bash -c "command -v debugfs >/dev/null && command -v mke2fs >/dev/null || (apt-get update -qq && apt-get install -y -qq e2fsprogs)"
if ($LASTEXITCODE -ne 0) { Remove-Item -LiteralPath $tmp, $tmpReseaux -ErrorAction SilentlyContinue; Arret "installation de e2fsprogs dans WSL impossible" }

# --- lecteur confie a WSL, outil lance, lecteur rendu a Windows dans tous les cas
# WSL reste allume pendant toute l'operation (usbipd attach --wsl exige une distribution en marche)
$veille = Start-Process wsl.exe -ArgumentList '-u', 'root', '-e', 'sleep', '3600' -WindowStyle Hidden -PassThru
$code = 1; $lie = $false; $attache = $false
try {
  Start-Sleep -Seconds 2
  $avant = @(Wsl-Texte -u root -e lsblk -dnpo NAME)
  if (-not $dejaPartage) {
    usbipd bind --busid $BusId
    if ($LASTEXITCODE -ne 0) { throw "usbipd bind a echoue pour $BusId" }
    $lie = $true
  }
  usbipd attach --wsl --busid $BusId
  if ($LASTEXITCODE -ne 0) { throw "usbipd attach a echoue (lecteur utilise par un autre programme, ou pare-feu qui bloque usbipd ?)" }
  $attache = $true
  & wsl.exe -u root -e modprobe usb-storage
  $nouveau = @()
  for ($i = 0; $i -lt 20 -and $nouveau.Count -eq 0; $i++) {
    Start-Sleep -Seconds 1
    $apres = @(Wsl-Texte -u root -e lsblk -dnpo NAME)
    $nouveau = @($apres | Where-Object { $_ -and ($avant -notcontains $_) })
  }
  if ($nouveau.Count -ne 1) { throw "carte introuvable dans WSL apres le branchement du lecteur ($($nouveau.Count) disque(s) nouveau(x)) : carte bien inseree ? lecteur pris en charge ?" }
  $nom = $nouveau[0].Trim() -replace '^/dev/', ''
  Write-Host "Carte vue dans WSL : /dev/$nom"
  $opts = @('--disque', $nom)
  if ($confWsl) { $opts += @('--configuration', $confWsl) }
  if ($reseauxWsl) { $opts += @('--reseaux', $reseauxWsl) }
  if ($Diagnostic) { $opts += '--diagnostic' }
  if ($CorrigerWifi) { $opts += '--wifi-seul' }
  if ($Essai) { $opts += '--essai' }
  & wsl.exe -u root --cd $ici -e bash ./preparer-carte-sd.sh @opts
  $code = $LASTEXITCODE
}
catch { Write-Host "ERREUR : $($_.Exception.Message)" -ForegroundColor Red; $code = 1 }
finally {
  # (pas de « 2>$null » sur un programme externe : sous PowerShell 5.1 avec ErrorActionPreference=Stop, il ferait echouer le script)
  if ($attache) { & wsl.exe -u root -e sync; usbipd detach --busid $BusId | Out-Null }
  if ($lie) { usbipd unbind --busid $BusId | Out-Null }
  if ($veille -and -not $veille.HasExited) { Stop-Process -Id $veille.Id -Force -ErrorAction SilentlyContinue }
}
if ($code -ne 0) { Arret "$(if ($Diagnostic) { 'le diagnostic' } elseif ($CorrigerWifi) { 'la correction du Wi-Fi' } else { 'la preparation' }) de la carte a echoue (voir ci-dessus) ; le lecteur a ete rendu a Windows" }
Write-Host "Lecteur rendu a Windows : retirer la carte, puis la remettre dans la camera." -ForegroundColor Green
}
finally {
  Remove-Item -LiteralPath $tmp, $tmpReseaux -ErrorAction SilentlyContinue
}
