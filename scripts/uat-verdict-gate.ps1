param(
  [Parameter(Mandatory = $true)][string]$Path
)

$ErrorActionPreference = 'Stop'

if (-not (Test-Path -LiteralPath $Path)) {
  Write-Error "UAT file not found: $Path"
  exit 2
}

$text = Get-Content -LiteralPath $Path -Raw -Encoding UTF8
$lines = Get-Content -LiteralPath $Path -Encoding UTF8

# Frontmatter status
$status = ''
if ($text -match '(?m)^status:\s*(\S+)\s*$') { $status = $Matches[1].Trim() }

# Split into sections by "### " headings
$sections = @()
$current = $null
foreach ($line in $lines) {
  if ($line -match '^###\s+(\d+)\.\s+') {
    if ($null -ne $current) { $sections += ,$current }
    $current = [ordered]@{ num = [int]$Matches[1]; lines = New-Object System.Collections.Generic.List[string] }
    $current.lines.Add($line)
    continue
  }
  if ($null -ne $current) {
    # stop section at next H2/H1 boundary
    if ($line -match '^##\s+' -or $line -match '^#\s+') {
      $sections += ,$current
      $current = $null
      continue
    }
    $current.lines.Add($line)
  }
}
if ($null -ne $current) { $sections += ,$current }

$pending = 0
$verdicts = 0
$badVerdicts = @()

foreach ($sec in $sections) {
  $block = ($sec.lines -join "`n")
  $m = [regex]::Match($block, '(?m)^result:\s*(.+?)\s*$')
  if (-not $m.Success) { continue }
  $result = $m.Groups[1].Value.Trim()

  if ($result -eq '[pending]') {
    $pending++
    continue
  }

  if ($result -eq 'pass' -or $result -eq 'fail') {
    $verdicts++
    $missing = @()
    foreach ($field in @('verified_by', 'verified_at', 'evidence')) {
      $fm = [regex]::Match($block, "(?m)^${field}:\s*(\S.*)$")
      if (-not $fm.Success) { $missing += $field; continue }
      $val = $fm.Groups[1].Value.Trim()
      if ($val -eq '' -or $val -eq '[]' -or $val -eq 'null' -or $val -eq 'TBD') { $missing += $field }
    }
    if ($missing.Count -gt 0) {
      $badVerdicts += ("section {0}: missing/empty {1}" -f $sec.num, ($missing -join ', '))
    }
    continue
  }

  # Any other result value is invalid for this gate.
  $badVerdicts += ("section {0}: invalid result '{1}'" -f $sec.num, $result)
}

if ($badVerdicts.Count -gt 0) {
  Write-Error ("UAT verdict gate FAIL: verdicts missing required fields or invalid.`n" + ($badVerdicts -join "`n"))
  exit 2
}

if ($status -eq 'complete' -and $pending -gt 0) {
  Write-Error ("UAT verdict gate FAIL: status is complete but {0} checkpoint(s) are still [pending]." -f $pending)
  exit 1
}

Write-Output ("UAT verdict gate OK: status={0}; sections={1}; pending={2}; verdicts={3}" -f $status, $sections.Count, $pending, $verdicts)
exit 0
