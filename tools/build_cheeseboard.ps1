$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
$desktop = Join-Path $root 'cheeseboard'
$output = Join-Path $root 'build\cheeseboard'
$web = Join-Path $desktop 'web'
$resource = Join-Path $desktop 'app_windows_amd64.syso'

Push-Location $root
try {
    flutter build web --no-web-resources-cdn --output $web
    if ($LASTEXITCODE -ne 0) { throw 'CouchMouse Web build failed.' }
    # Flutter stages web builds in build/web before moving them to the output
    # directory. Check the bundle before embedding it in the executable.
    $requiredWebFiles = @(
        'index.html',
        'main.dart.js',
        'flutter_bootstrap.js',
        'canvaskit\canvaskit.wasm',
        'assets\AssetManifest.bin.json',
        'assets\FontManifest.json',
        'assets\assets\fonts\PlusJakartaSans.ttf',
        'assets\assets\fonts\roboto\v32\KFOmCnqEu92Fr1Me4GZLCzYlKw.woff2',
        'assets\fonts\MaterialIcons-Regular.otf'
    )
    foreach ($file in $requiredWebFiles) {
        $asset = Get-Item -LiteralPath (Join-Path $web $file) -ErrorAction SilentlyContinue
        if (!$asset -or $asset.PSIsContainer -or $asset.Length -eq 0) {
            throw "CouchMouse Web asset missing or empty: $file. Run Flutter web builds one at a time."
        }
    }
    New-Item -ItemType Directory -Force -Path $output | Out-Null
    Set-Location $desktop
    go run github.com/akavel/rsrc@v0.10.2 -arch amd64 -manifest app.manifest -o $resource
    if ($LASTEXITCODE -ne 0) { throw 'Could not embed the Windows manifest.' }
    go build -ldflags '-H=windowsgui' -o (Join-Path $output 'CheeseBoard.exe') .
    if ($LASTEXITCODE -ne 0) { throw 'Cheese Board build failed.' }
} finally {
    Pop-Location
    if (Test-Path -LiteralPath $resource) { Remove-Item -LiteralPath $resource }
}
