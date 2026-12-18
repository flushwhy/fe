$ErrorActionPreference = 'Stop'

# Remove the command shim created during installation.
Remove-BinFile -Name 'fe'
