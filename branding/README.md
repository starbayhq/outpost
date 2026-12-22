# Starbay Outpost

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="svg/logo-dark.svg">
    <img src="svg/logo.svg" alt="Outpost’s logo: a satellite with two solar panels, above the sunlit horizon." width="128" height="128">
  </picture>
</p>

**Your server. Always on.**

Introduce the project as **Starbay Outpost**, then use **Outpost**. The satellite is one of four views of the same sunrise in the Starbay family.

| Where | Use |
| --- | --- |
| Top of the [README](../README.md) | [Cover](svg/cover.svg) at full width |
| GitHub social preview | [1280 × 640 PNG](social-preview.png) |
| A page with a plain background | [Logo for light surfaces](svg/logo.svg) or [logo for dark surfaces](svg/logo-dark.svg), at least 20 px wide |
| Plain text | [Seven lines of ASCII](ascii.txt) |
| A terminal with a monospaced Braille font | [One color](braille.txt) or the [body](braille-body.txt) and [light](braille-light.txt) layers together, 24 columns by 12 rows |

Preserve the Braille blanks (`U+2800`) so the layers line up. Keep artwork out of command reports and redirected output.

## Check the files

These are approved exports. Copy them unchanged. To check every file against the [recorded checksums](SHA256SUMS), run this from the repository root.

```sh
shasum -a 256 -c branding/SHA256SUMS
```

If a check fails, compare the file with the approved export before updating the manifest.
