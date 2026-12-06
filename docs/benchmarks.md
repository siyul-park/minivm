# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 6.353 µs · 0B · 0a | 6.318 µs · 0B · 0a | 3.921 µs · 0B · 0a | 1.62× | — | 2.077 µs · 1024B · 128a | 30.46 µs · 96288B · 388a | 15.98 µs · 14376B · 256a | 59.81 µs · 78016B · 770a | 11.16 µs · 5712B · 266a | — | 23.07 µs · 2308B · 276a |
| any-add-fused | 4.626 ms · 0B · 0a | 4.632 ms · 0B · 0a | 117.4 µs · 0B · 0a | 39.4× | — | 32.57 µs · 0B · 0a | — | — | — | — | — | 9.912 ms · 1600911B · 200021a |
| any-add-split | 6.432 ms · 0B · 0a | 4.629 ms · 0B · 0a | 115.2 µs · 0B · 0a | 55.8× | — | 31.39 µs · 0B · 0a | — | — | — | — | — | 9.896 ms · 1600885B · 200020a |
| binary-trees | 1.199 ms · 768B · 8a | 1.204 ms · 768B · 8a | 446.9 µs · 768B · 8a | 2.68× | — | 246.6 µs · 201936B · 8414a | 3.079 ms · 1468184B · 62877a | 8.775 ms · 6995666B · 92703a | 7.163 ms · 5198701B · 69052a | 22.37 ms · 19457606B · 280714a | — | 22.6 ms · 15128178B · 446106a |
| branch-tree | 832.7 ns · 0B · 0a | 11.13 ns · 0B · 0a | 73.43 ns · 0B · 0a | 11.3× | 641.9 ns · 16B · 1a | 109.8 ns · 0B · 0a | 34.84 µs · 95384B · 660a | 11.16 µs · 2464B · 9a | 19.65 µs · 1992B · 196a | 17.4 µs · 2168B · 203a | — | 14.52 µs · 1640B · 219a |
| checked-sum | 4.059 ms · 0B · 0a | 3.776 ms · 0B · 0a | 255.4 µs · 0B · 0a | 15.9× | — | 70.27 µs · 0B · 0a | 12.71 ms · 4090061B · 499991a | — | 23.62 ms · 4780615B · 597520a | 13.18 ms · 3982818B · 497781a | — | 10.97 ms · 1600948B · 200021a |
| closure-counter | 4.377 µs · 64B · 2a | 4.374 µs · 64B · 2a | 751.6 ns · 64B · 2a | 5.82× | — | 42.93 ns · 0B · 0a | 31.79 µs · 92272B · 261a | 11 µs · 152B · 3a | 14.77 µs · 1264B · 13a | 61.13 µs · 58312B · 659a | — | 70.82 µs · 35628B · 922a |
| coroutine-gen | 40.89 µs · 240B · 3a | 40.93 µs · 240B · 3a | 41.02 µs · 240B · 3a | 0.997× | — | 42.77 µs · 208B · 7a | — | 241.6 µs · 149936B · 649a | 449.8 µs · 330650B · 6719a | 148.7 µs · 91800B · 3646a | — | — |
| fannkuch | 525.1 µs · 34608B · 1442a | 502.3 µs · 34608B · 1442a | 131.6 µs · 34608B · 1442a | 3.99× | — | 26.43 µs · 17280B · 720a | 1.59 ms · 456578B · 25621a | 1.213 ms · 443135B · 1460a | 16.05 ms · 14005361B · 164946a | 2.558 ms · 1367677B · 16944a | — | 3.514 ms · 2501436B · 88439a |
| fnv1a64 | 87.75 µs · 16400B · 2049a | 87.93 µs · 16400B · 2049a | 1.13 µs · 16400B · 2049a | 77.7× | — | 953.9 ns · 0B · 0a | 127.4 µs · 120808B · 3838a | — | 1.114 ms · 608258B · 18475a | 284.6 µs · 162921B · 7429a | — | 104.4 µs · 17282B · 2074a |
| host-call | 60.7 µs · 0B · 0a | 60.58 µs · 0B · 0a | 60.67 µs · 0B · 0a | 1× | — | 3.517 µs · 0B · 0a | 132.5 µs · 139264B · 3073a | 93.28 µs · 22536B · 1079a | 553.5 µs · 158048B · 14585a | 78.55 µs · 14920B · 1799a | — | 415 µs · 340640B · 9231a |
| i64-wide-fib | 18.25 ms · 2913440B · 364178a | 13.96 ms · 1942288B · 242785a | 452.2 µs · 16B · 1a | 40.4× | — | 251.5 µs · 0B · 0a | 18.61 µs · 90520B · 52a | — | 117.4 ms · 64193285B · 1942305a | 272.6 ms · 253472856B · 4248839a | — | 98.07 ms · 98686596B · 2138708a |
| indirect-recursive-fib | 725.2 µs · 0B · 0a | 726.9 µs · 0B · 0a | 43.77 µs · 0B · 0a | 16.6× | 80.7 µs · 8B · 1a | 29.53 µs · 0B · 0a | 1.493 ms · 319345B · 28655a | 1.601 ms · 704B · 2a | 1.788 ms · 4680B · 39a | 9.226 ms · 10158184B · 109494a | — | 18.34 ms · 13061313B · 394061a |
| iterative-fib | 718.2 ns · 0B · 0a | 718.1 ns · 0B · 0a | 66.84 ns · 0B · 0a | 10.7× | 78.04 ns · 8B · 1a | 12.22 ns · 0B · 0a | 19.59 µs · 90592B · 61a | 879.7 ns · 160B · 0a | 3.449 µs · 368B · 20a | 4.642 µs · 2448B · 88a | — | 4.31 µs · 944B · 81a |
| mandelbrot | 191.2 µs · 0B · 0a | 157.7 µs · 0B · 0a | 10.51 µs · 0B · 0a | 18.2× | — | 6.34 µs · 0B · 0a | 756.2 µs · 292345B · 25008a | 370.6 µs · 169408B · 661a | 6.339 ms · 5558653B · 104191a | 1.118 ms · 324979B · 23643a | — | 982.8 µs · 365397B · 22513a |
| map-churn | 1.951 ms · 786608B · 49a | 1.944 ms · 786608B · 49a | 551.7 µs · 786608B · 49a | 3.54× | — | 534.3 µs · 19024B · 5a | — | 8.94 ms · 7213816B · 6563a | 11.69 ms · 2369298B · 176707a | — | — | 39.87 ms · 24395146B · 725811a |
| map-items | 1.856 ms · 163232B · 4228a | 1.874 ms · 163232B · 4228a | 590.1 µs · 169984B · 4580a | 3.15× | — | 274.7 µs · 57584B · 929a | 5.351 ms · 4080467B · 69972a | — | 80.11 ms · 82246992B · 954372a | 6.275 ms · 3412867B · 134877a | — | 4.992 ms · 1747167B · 139270a |
| map-iter | 1.368 ms · 58320B · 101a | 1.353 ms · 58320B · 101a | 209.7 µs · 58320B · 101a | 6.53× | — | 393.5 µs · 19024B · 5a | — | 9.455 ms · 6177877B · 26325a | 17.38 ms · 13957122B · 201529a | — | — | 4.395 ms · 972923B · 93724a |
| map-ops | 52.8 µs · 12976B · 4a | 51.05 µs · 12976B · 4a | 10.24 µs · 12976B · 4a | 5.16× | — | 8.496 µs · 4904B · 3a | — | 210.7 µs · 114328B · 198a | 282.1 µs · 66728B · 4078a | — | — | 836.9 µs · 501519B · 15813a |
| map-string | 4.97 ms · 174184B · 9244a | 4.986 ms · 174184B · 9244a | 1.432 ms · 554400B · 12254a | 3.47× | — | 841.9 µs · 52632B · 2112a | 6.62 ms · 1463608B · 126292a | 7.556 ms · 967132B · 9917a | 11.84 ms · 590598B · 59508a | 6.378 ms · 1037292B · 80209a | — | 6.734 ms · 1281191B · 94103a |
| mat-mul | 249.4 µs · 6216B · 6a | 249.8 µs · 6216B · 6a | 7.206 µs · 6216B · 6a | 34.6× | — | 4.217 µs · 6144B · 3a | 1.064 ms · 431714B · 34871a | 497.1 µs · 143168B · 478a | 859.4 µs · 61304B · 537a | 1.053 ms · 90712B · 9350a | — | 620.1 µs · 36612B · 6036a |
| n-body | 398.6 µs · 504B · 14a | 335.1 µs · 504B · 14a | 14.04 µs · 504B · 14a | 28.4× | — | 5.805 µs · 0B · 0a | 1.139 ms · 386897B · 35892a | 863.4 µs · 258913B · 2002a | 2.407 ms · 658436B · 81545a | 1.778 ms · 382714B · 34975a | — | 1.194 ms · 445459B · 20669a |
| n-queens | 224.8 µs · 120B · 6a | 255.9 µs · 120B · 6a | 22.69 µs · 120B · 6a | 9.91× | — | 4.316 µs · 0B · 0a | 741.3 µs · 234865B · 17784a | 433.3 µs · 14423B · 63a | 855.3 µs · 7424B · 35a | 1.07 ms · 410346B · 5147a | — | 1.408 ms · 766004B · 33371a |
| naive-checksum | 161.6 µs · 0B · 0a | 94.31 µs · 0B · 0a | 10.13 µs · 0B · 0a | 16× | — | 2.576 µs · 0B · 0a | 477.3 µs · 235753B · 18206a | 393 µs · 174768B · 682a | 665.3 µs · 155640B · 19402a | 578.7 µs · 163817B · 20409a | — | 230.7 µs · 8977B · 2071a |
| permutation-flips | 86.85 µs · 7680B · 128a | 85.22 µs · 7680B · 128a | 13.75 µs · 7680B · 128a | 6.32× | — | 2.069 ns · 0B · 0a | 443 µs · 292857B · 9856a | 181.9 µs · 78808B · 451a | 399.9 µs · 122504B · 765a | 373.6 µs · 111976B · 2368a | — | 760.3 ns · 528B · 13a |
| recursive-fib-20 | 427.9 µs · 0B · 0a | 438 µs · 0B · 0a | 30.46 µs · 0B · 0a | 14× | 43.16 µs · 8B · 1a | 22.44 µs · 0B · 0a | 1.434 ms · 319345B · 28655a | 1.593 ms · 704B · 2a | 1.966 ms · 4680B · 39a | 9.13 ms · 9807912B · 109494a | — | 8.304 ms · 8302697B · 192848a |
| recursive-fib-35 | 582.2 ms · 0B · 0a | 596.3 ms · 0B · 0a | 42.12 ms · 0B · 0a | 13.8× | 58.85 ms · 8B · 1a | 30.54 ms · 0B · 0a | 1.902 s · 312797184B · 39088167a | 2.174 s · 971008B · 3793a | 2.79 s · 375360B · 46373a | 12.42 s · 13378023472B · 149349976a | — | — |
| sieve | 12.14 µs · 1048B · 2a | 12.07 µs · 1048B · 2a | 726.5 ns · 1048B · 2a | 16.7× | 706.8 ns · 8B · 1a | 296.3 ns · 0B · 0a | 105.3 µs · 122504B · 1611a | 39.84 µs · 18416B · 44a | 64.25 µs · 1872B · 25a | 56.4 µs · 5704B · 30a | — | 56.01 µs · 4368B · 795a |
| sort-stress | 317.6 µs · 5136B · 512a | 300 µs · 5136B · 512a | 9.287 µs · 5136B · 512a | 34.2× | — | 4.172 µs · 1024B · 2a | 1.004 ms · 270945B · 19965a | 660.4 µs · 36567B · 365a | 1.307 ms · 49104B · 3621a | 1.304 ms · 23448B · 2034a | — | 667.8 µs · 17474B · 1708a |
| spectral-norm | 338.2 µs · 648B · 6a | 287.6 µs · 648B · 6a | 8.852 µs · 648B · 6a | 38.2× | — | 3.928 µs · 576B · 3a | 1.515 ms · 571371B · 54822a | 838.2 µs · 234784B · 925a | 1.861 ms · 275337B · 33729a | 3.573 ms · 2457134B · 52718a | — | 3.001 ms · 2448024B · 74233a |
| string-build | 480.4 µs · 85408B · 4107a | 465.7 µs · 85408B · 4107a | 369.9 µs · 85408B · 4107a | 1.3× | — | 306 µs · 855891B · 5001a | 1.809 ms · 2211276B · 36101a | 1.827 ms · 1078110B · 13859a | 2.424 ms · 1147383B · 26883a | 1.799 ms · 1326243B · 24469a | — | 2.186 ms · 2372771B · 41432a |
| string-compare | 792.9 µs · 21136B · 1284a | 792.6 µs · 21136B · 1284a | 144.7 µs · 21136B · 1284a | 5.48× | — | 54.02 µs · 9632B · 1585a | 1.285 ms · 296281B · 20528a | 853.5 µs · 59712B · 3431a | 1.697 ms · 50744B · 3848a | 1.339 ms · 209521B · 5520a | — | 1.607 ms · 503604B · 31846a |
| struct-tree-walk | 177.2 µs · 768B · 8a | 179.6 µs · 768B · 8a | 81.26 µs · 768B · 8a | 2.18× | — | 2.07 ns · 0B · 0a | 531.8 µs · 458379B · 5114a | 1.11 ms · 818513B · 11253a | 857.6 µs · 558961B · 6149a | 2.699 ms · 2570663B · 34797a | — | 891.3 ns · 600B · 17a |
| tail-ping-pong | 17.11 µs · 0B · 0a | 17.08 µs · 0B · 0a | 411.1 ns · 0B · 0a | 41.6× | — | 788.8 ns · 0B · 0a | 82.95 µs · 106112B · 2001a | 27.3 µs · 21856B · 85a | 87.51 µs · 13984B · 1726a | 92 µs · 14280B · 1731a | — | 398.4 µs · 348832B · 9016a |
| tail-sum | 16.73 µs · 0B · 0a | 16.86 µs · 0B · 0a | 579.1 ns · 0B · 0a | 28.9× | — | 324.2 ns · 0B · 0a | 82.9 µs · 106112B · 2001a | 27.78 µs · 21856B · 85a | 90.36 µs · 13984B · 1726a | 91.39 µs · 14280B · 1731a | — | 58.87 µs · 4608B · 1017a |
| typed-array-sum | 4.463 µs · 0B · 0a | 4.507 µs · 0B · 0a | 229.7 ns · 0B · 0a | 19.4× | 187.4 ns · 8B · 1a | 2.067 ns · 0B · 0a | 34.57 µs · 94208B · 513a | 6.378 µs · 4000B · 15a | 20.64 µs · 2080B · 238a | 13.2 µs · 2496B · 246a | — | — |
| xorshift-i64 | 76.58 µs · 18424B · 2046a | 76.62 µs · 18424B · 2046a | 1.157 µs · 18424B · 2046a | 66.2× | — | 354.8 ns · 0B · 0a | 79.43 µs · 107608B · 2188a | — | 738.3 µs · 447258B · 12736a | 311.4 µs · 199938B · 7772a | — | 68.51 µs · 13545B · 1317a |

<!-- benchmark-table:end -->

## Method

The timed loop excludes fixture loading, compilation, module construction, function lookup, and correctness checks where the runtime permits it. `quick`, `standard`, and `deep` use 100 ms, 300 ms, and 1 s target times; `—` denotes an unavailable or intentionally inapplicable runtime.

CI publishes this table from a shared `ubuntu-24.04-arm` runner: `standard` on each code push to `main`, `deep` weekly. Read it as ratios between runtimes in one run. Differences between two runs include runner noise, and numbers from another machine are not comparable. Use `make benchmark-diff` to judge a change.

## Ownership

- `benchmarks/registry` owns benchmark metadata and runtime source attachment.
- `benchmarks/fixtures` owns benchmark source and native implementations.
- `benchmarks/cmd/benchreport` owns this generated table.

## Related

- `../benchmarks/README.md` — fixture, registry, runtime, and measurement contract
- `writing.md` — Markdown document rules
- `testing.md` — test structure and validation
