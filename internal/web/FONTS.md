# The typefaces built into rolly

The rolodex page uses three typefaces. rolly serves its own copies, so nothing is fetched from the
internet when the page opens. The owner approved adding them on 2026-12-18.

| Typeface | Used for | Licence | Its own project |
|---|---|---|---|
| Bricolage Grotesque | Headings and the big numbers | SIL Open Font License 1.1 | <https://github.com/ateliertriay/bricolage> |
| Inter | Everything else | SIL Open Font License 1.1 | <https://github.com/rsms/inter> |
| JetBrains Mono | Emails, tags and other fixed-width text | SIL Open Font License 1.1 | <https://github.com/JetBrains/JetBrainsMono> |

The font files are in `static/fonts/`, each beside its licence (`OFL-<name>.txt`, copied from the
typeface's own project). The licences are built into the program with the fonts, so every copy of
rolly carries them. None of the three reserves its name.

## Where each file came from

The files are the ones Google Fonts serves for these typefaces, one per alphabet, downloaded on
2026-12-18. `static/fonts.css` tells the browser which file covers which characters, so only the
alphabets a page needs are read. The checksum lets anyone confirm a file is unchanged.

| File | Weights | Bytes | SHA-256 | From |
|---|---|---|---|---|
| `bricolage-grotesque-vietnamese.woff2` | 600 to 700 | 12996 | `9a128ab001c24b067295d8345843adafbe718773f34b8b2f174376435513d2d7` | <https://fonts.gstatic.com/s/bricolagegrotesque/v10/3y9K6as8bTXq_nANBjzKo3IeZx8z6up5BeSl9D4dj_x9PpZBMlGHInHWVyNJtvI.woff2> |
| `bricolage-grotesque-latin-ext.woff2` | 600 to 700 | 30748 | `e9da3d62d225c10673371e98f0d16030ce007c65c5d7bc6461cdcd3d3c78235f` | <https://fonts.gstatic.com/s/bricolagegrotesque/v10/3y9K6as8bTXq_nANBjzKo3IeZx8z6up5BeSl9D4dj_x9PpZBMlGGInHWVyNJtvI.woff2> |
| `bricolage-grotesque-latin.woff2` | 600 to 700 | 77280 | `7f7c2ed04436c9404a4fcfc61fa6ac600ba2adc2113045b64d2fcb575807d8e8` | <https://fonts.gstatic.com/s/bricolagegrotesque/v10/3y9K6as8bTXq_nANBjzKo3IeZx8z6up5BeSl9D4dj_x9PpZBMlGIInHWVyNJ.woff2> |
| `inter-cyrillic-ext.woff2` | 400 to 600 | 25856 | `5c1368cd7e58bef125af1148b03939442a276e2d030c1482bd4515bd85f09e00` | <https://fonts.gstatic.com/s/inter/v21/UcC73FwrK3iLTeHuS_nVMrMxCp50SjIa2JL7W0Q5n-wU.woff2> |
| `inter-cyrillic.woff2` | 400 to 600 | 18540 | `b79dfca183e19e3577c90b4add05baa6a75716d5e58bf61af6630a7412f57602` | <https://fonts.gstatic.com/s/inter/v21/UcC73FwrK3iLTeHuS_nVMrMxCp50SjIa0ZL7W0Q5n-wU.woff2> |
| `inter-greek-ext.woff2` | 400 to 600 | 11244 | `5f0b6a188c6e7e0be0dae66440ebf35e9d2bb44975c087ca94031d43a97dbdbc` | <https://fonts.gstatic.com/s/inter/v21/UcC73FwrK3iLTeHuS_nVMrMxCp50SjIa2ZL7W0Q5n-wU.woff2> |
| `inter-greek.woff2` | 400 to 600 | 18972 | `1932849ebef7791733ea0d5c776682404405972ca981bb307652585224b8d3c0` | <https://fonts.gstatic.com/s/inter/v21/UcC73FwrK3iLTeHuS_nVMrMxCp50SjIa1pL7W0Q5n-wU.woff2> |
| `inter-vietnamese.woff2` | 400 to 600 | 10284 | `aa031584c23259a29684cd3a10827d44864fbcf3e1d60752e967ae296752a0dc` | <https://fonts.gstatic.com/s/inter/v21/UcC73FwrK3iLTeHuS_nVMrMxCp50SjIa2pL7W0Q5n-wU.woff2> |
| `inter-latin-ext.woff2` | 400 to 600 | 84800 | `67278d9f80ca49fbd23c1be15a0e541eb8fd4480ef4b48a4594ee48cf181039b` | <https://fonts.gstatic.com/s/inter/v21/UcC73FwrK3iLTeHuS_nVMrMxCp50SjIa25L7W0Q5n-wU.woff2> |
| `inter-latin.woff2` | 400 to 600 | 48260 | `b7d69bafd0704aab5f420a560e89d7d1d9794670d298c0f9c643313cc15fbe38` | <https://fonts.gstatic.com/s/inter/v21/UcC73FwrK3iLTeHuS_nVMrMxCp50SjIa1ZL7W0Q5nw.woff2> |
| `jetbrains-mono-cyrillic-ext.woff2` | 400 to 500 | 1664 | `9343de2ca5d9549f792e7962375af8efb0f320c7643bfd36c884b5a30e5c396f` | <https://fonts.gstatic.com/s/jetbrainsmono/v24/tDbv2o-flEEny0FZhsfKu5WU4zr3E_BX0PnT8RD8yKwBNntkaToggR7BYRbKPx3cwgknk-6nFg.woff2> |
| `jetbrains-mono-cyrillic.woff2` | 400 to 500 | 8892 | `4995a9a43ac659ec32fcd8b463755cd6a07b31a6e6b3894a6a153b661cf490e2` | <https://fonts.gstatic.com/s/jetbrainsmono/v24/tDbv2o-flEEny0FZhsfKu5WU4zr3E_BX0PnT8RD8yKwBNntkaToggR7BYRbKPxTcwgknk-6nFg.woff2> |
| `jetbrains-mono-greek.woff2` | 400 to 500 | 6800 | `49c3da6c9a2b279b0f1f860f5cfb1f5dc38d88a5c7be9c9b1837bbc4e3db6111` | <https://fonts.gstatic.com/s/jetbrainsmono/v24/tDbv2o-flEEny0FZhsfKu5WU4zr3E_BX0PnT8RD8yKwBNntkaToggR7BYRbKPxPcwgknk-6nFg.woff2> |
| `jetbrains-mono-vietnamese.woff2` | 400 to 500 | 5872 | `d44eb1936043a56038eb02dd70b243f379bef65783f94ec12f277550720411f1` | <https://fonts.gstatic.com/s/jetbrainsmono/v24/tDbv2o-flEEny0FZhsfKu5WU4zr3E_BX0PnT8RD8yKwBNntkaToggR7BYRbKPx_cwgknk-6nFg.woff2> |
| `jetbrains-mono-latin-ext.woff2` | 400 to 500 | 11596 | `9c38cb2d0d2d93c1ee6e21fa78db76f13ea7e15e15cc64214c7ca89b6aaa35c4` | <https://fonts.gstatic.com/s/jetbrainsmono/v24/tDbv2o-flEEny0FZhsfKu5WU4zr3E_BX0PnT8RD8yKwBNntkaToggR7BYRbKPx7cwgknk-6nFg.woff2> |
| `jetbrains-mono-latin.woff2` | 400 to 500 | 31340 | `2c32b9b3ee358c119e210f6f5195f9bd34894d78a785ff2e95d60e718e400af4` | <https://fonts.gstatic.com/s/jetbrainsmono/v24/tDbv2o-flEEny0FZhsfKu5WU4zr3E_BX0PnT8RD8yKwBNntkaToggR7BYRbKPxDcwgknk-4.woff2> |

Total: 16 files, 405144 bytes.

## Updating them

Newer versions are not picked up by themselves. To update, download the files again from the same
place, check each licence is still the open font licence, replace the files and this table, and
run the tests: one test checks that every file `fonts.css` names is there and is a font.
