param([string]$Items, [switch]$Strict, [switch]$Offline, [switch]$Sweep)
$ErrorActionPreference = 'Stop'
if ($Items) {
    if ($Offline -or $Sweep) { throw 'Use -Items only with a fresh clipboard comparison' }
    $Items = (Resolve-Path -LiteralPath $Items).Path
}
Push-Location (Join-Path $PSScriptRoot '../..')
try {
    $dir = Join-Path (Get-Location) 'dist/ee-reference'
    $out = Join-Path (Get-Location) 'dist/parity'
    if ($Sweep) { $out = Join-Path $out 'sweep' }
    $revision = 'a025aebee21c7cda8076186806df482bba791204'
    New-Item -ItemType Directory -Force $out | Out-Null
    if (!$Offline) {
        if (!(Test-Path $dir)) {
            git clone --depth 1 --branch v1.0.104 https://github.com/Kvan7/Exiled-Exchange-2.git $dir
            if ($LASTEXITCODE) { throw 'Reference checkout failed' }
        }
        if ((git -C $dir rev-parse HEAD) -ne $revision) { throw 'Unexpected reference revision' }
        git -C $dir diff --quiet HEAD -- renderer
        if ($LASTEXITCODE) { throw 'Reference renderer has local changes' }
        $cases = @()
        foreach ($folder in 'internal/item/testdata', 'internal/trade/testdata', $Items) {
            if (!$folder) { continue }
            foreach ($file in Get-ChildItem -LiteralPath $folder -File -Filter '*.txt' | Sort-Object Name) {
                $raw = [IO.File]::ReadAllText($file.FullName)
                $i = 0
                foreach ($part in ($raw -split '(?m)(?=^Item Class:|^Класс предмета:)')) {
                    if ($part.Trim()) {
                        $cases += @{name="$([IO.Path]::GetFileName($folder))/$($file.BaseName)-$i";raw=$part.Trim()}
                        $i++
                    }
                }
            }
        }
        $cases += @{name='example';raw=[IO.File]::ReadAllText((Resolve-Path internal/item/example.txt))}
        if ($Sweep) { $env:GOORB_TEMPLATES = (Resolve-Path internal/item/stats.tsv).Path }
        $env:GOORB_REFERENCE = Join-Path $out 'input.json'
        [IO.File]::WriteAllText($env:GOORB_REFERENCE, (ConvertTo-Json -InputObject $cases -Compress))
        Push-Location (Join-Path $dir 'renderer')
        try {
            if (!(Test-Path node_modules/vitest/vitest.mjs)) {
                npm ci --ignore-scripts --no-audit --no-fund --legacy-peer-deps
                if ($LASTEXITCODE) { throw 'Reference dependency install failed' }
            }
            Copy-Item "$PSScriptRoot/reference.test.ts" specs/goorb-reference.test.ts
            node node_modules/vitest/vitest.mjs run specs/goorb-reference.test.ts
            if ($LASTEXITCODE) { throw 'Reference parser failed' }
            Move-Item -LiteralPath $env:GOORB_REFERENCE -Destination (Join-Path $out 'reference.json') -Force
        } finally { Pop-Location }
    }
    $env:GOORB_PARITY = $out
    $env:GOORB_PARITY_STRICT = [int]$Strict.IsPresent
    go test ./internal/trade -run '^TestPropertyParity$' -count=1 -v
    if ($LASTEXITCODE) { throw 'Comparison failed' }
    Write-Output "Reports: $out"
} finally {
    Remove-Item Env:GOORB_REFERENCE,Env:GOORB_PARITY,Env:GOORB_TEMPLATES,Env:GOORB_PARITY_STRICT -ErrorAction SilentlyContinue
    Pop-Location
}
