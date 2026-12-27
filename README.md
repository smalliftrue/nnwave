nnwave is a command-line utility that can check for violations of, and correct .mscz files to comply with the Cal Band musescore template.

## Building
You need Go 1.22+
```
cd nnwave
go build -o nnwave .
```

## Usage
### Check
```
nnwave check [-minor|-reg|-major] score.mscz
```
Checks for discrepancies based on severity.

### Comply with Cal Band Template / Expose Third Beats / Fix Accidentals
```
nnwave [comply|expose|fixacc] [-p|-np] score.mscz out.mscz
```
-p only fixes Percussion parts, -np only fixes non-Perc parts. You may leave this blank to fix all parts.

### Multiple Commands
```
nnwave comply -p expose -np score.mscz out.mscz
```
You may chain these commands in a row.