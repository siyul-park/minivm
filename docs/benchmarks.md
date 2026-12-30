# Benchmarks

Compares deterministic workloads across minivm's stack interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Register | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 7.758 µs · 0B · 0a | 7.76 µs · 0B · 0a | 5.405 µs · 0B · 0a | 1.44× | — | 1.715 µs · 1024B · 128a | 33.88 µs · 96288B · 388a | 17.06 µs · 14376B · 256a | 69.74 µs · 78016B · 770a | 12.47 µs · 5712B · 266a | — | 30.04 µs · 2308B · 276a |
| any-add-dup | 5.158 ms · 0B · 0a | 5.159 ms · 0B · 0a | 62.87 µs · 0B · 0a | 82× | — | 42.86 µs · 0B · 0a | — | — | — | — | — | 13.91 ms · 1600946B · 200021a |
| any-add-split | 4.043 ms · 0B · 0a | 5.208 ms · 0B · 0a | 62.8 µs · 0B · 0a | 64.4× | — | 42.85 µs · 0B · 0a | — | — | — | — | — | 13.89 ms · 1600947B · 200021a |
| async-gather | 248 µs · 97384B · 429a | 256.8 µs · 97384B · 429a | 226.5 µs · 97384B · 429a | 1.09× | — | 182.7 µs · 3376B · 66a | — | 1.931 ms · 7219450B · 3249a | 1.345 ms · 777237B · 9707a | 427.8 µs · 186106B · 4529a | — | 398.6 µs · 58783B · 2596a |
| binary-trees | 1.264 ms · 768B · 8a | 1.265 ms · 768B · 8a | 538.2 µs · 768B · 8a | 2.35× | — | 235.8 µs · 201936B · 8414a | 3.56 ms · 1468184B · 62877a | 10.05 ms · 6995677B · 92703a | 8.875 ms · 5198704B · 69052a | 25.62 ms · 19457572B · 280714a | — | 27.71 ms · 14926217B · 437692a |
| branch-tree | 529.9 ns · 0B · 0a | 67.98 ns · 0B · 0a | 125.7 ns · 0B · 0a | 4.22× | 622.9 ns · 16B · 1a | 165 ns · 0B · 0a | 43.95 µs · 95384B · 660a | 15.23 µs · 2464B · 9a | 26.01 µs · 1992B · 196a | 23.23 µs · 2168B · 203a | — | 20.04 µs · 1640B · 219a |
| channel-pingpong | 540.5 µs · 60584B · 2081a | 543.2 µs · 60584B · 2081a | 576.6 µs · 60584B · 2081a | 0.937× | — | 186.6 µs · 264B · 3a | — | — | — | — | — | 384.8 µs · 34961B · 3117a |
| checked-sum | 1.924 ms · 0B · 0a | 1.924 ms · 0B · 0a | 239.8 µs · 0B · 0a | 8.03× | — | 87.98 µs · 0B · 0a | 14.78 ms · 4090054B · 499991a | — | 30.16 ms · 4780622B · 597520a | 16.98 ms · 3982814B · 497781a | — | 15.59 ms · 1600976B · 200022a |
| closure-counter | 4.342 µs · 64B · 2a | 4.209 µs · 64B · 2a | 855 ns · 64B · 2a | 5.08× | — | 39.82 ns · 0B · 0a | 39.16 µs · 92272B · 261a | 12.65 µs · 151B · 3a | 19.01 µs · 1264B · 13a | 79.72 µs · 58312B · 659a | — | 85.79 µs · 35628B · 922a |
| coroutine-gen | 47.26 µs · 240B · 3a | 47.24 µs · 240B · 3a | 9.696 µs · 1056B · 7a | 4.87× | — | 42.13 µs · 208B · 7a | — | 335.2 µs · 149936B · 649a | 608.1 µs · 330649B · 6719a | 199.5 µs · 91800B · 3646a | — | — |
| coroutine-pingpong | 144.7 µs · 640B · 6a | 145.1 µs · 656B · 6a | 43.93 µs · 57408B · 335a | 3.29× | — | 90.31 µs · 400B · 13a | — | 742 µs · 299928B · 1300a | 3.008 ms · 1822978B · 27767a | 1.156 ms · 772900B · 14463a | — | — |
| fannkuch | 327.5 µs · 34608B · 1442a | 344.1 µs · 34608B · 1442a | 173.5 µs · 34608B · 1442a | 1.89× | — | 33.26 µs · 17280B · 720a | 1.909 ms · 456578B · 25621a | 1.55 ms · 443135B · 1460a | 19.61 ms · 14005337B · 164946a | 3.385 ms · 1367677B · 16944a | — | 4.655 ms · 2501410B · 88439a |
| fasta | 329.6 µs · 65384B · 1851a | 346.5 µs · 65384B · 1851a | 61.48 µs · 120392B · 1315a | 5.36× | — | 17.65 µs · 21056B · 9a | 1.637 ms · 613972B · 37066a | 1.13 ms · 291032B · 2499a | 3.649 ms · 1350640B · 42245a | 1.946 ms · 393210B · 21840a | — | 1.121 ms · 154580B · 12783a |
| fnv1a64 | 13.5 µs · 16B · 1a | 13.48 µs · 16B · 1a | 1.118 µs · 4016B · 56a | 12.1× | — | 902.7 ns · 0B · 0a | 156.8 µs · 120808B · 3838a | — | 1.454 ms · 649043B · 20522a | 371.5 µs · 162921B · 7429a | — | 149.3 µs · 17282B · 2074a |
| host-call | 84.15 µs · 0B · 0a | 84.13 µs · 0B · 0a | 84.34 µs · 0B · 0a | 0.998× | — | 3.312 µs · 0B · 0a | 169 µs · 139264B · 3073a | 131.1 µs · 22536B · 1079a | 757.3 µs · 158048B · 14585a | 103.5 µs · 14920B · 1799a | — | 575.3 µs · 340633B · 9231a |
| i64-wide-fib | 5.385 ms · 16B · 1a | 4.842 ms · 16B · 1a | 664.7 µs · 16B · 1a | 8.1× | — | 238.9 µs · 0B · 0a | 22.61 µs · 90520B · 52a | — | 152 ms · 64192728B · 1942302a | 334.4 ms · 253472672B · 4248839a | — | 130.6 ms · 98686565B · 2138708a |
| indirect-recursive-fib | 647 µs · 0B · 0a | 638.9 µs · 0B · 0a | 58.41 µs · 0B · 0a | 11.1× | 99.95 µs · 8B · 1a | 35.08 µs · 0B · 0a | 1.894 ms · 319345B · 28655a | 1.96 ms · 703B · 2a | 2.496 ms · 4680B · 39a | 11.09 ms · 10158190B · 109494a | — | 22.43 ms · 12535910B · 372170a |
| iterative-fib | 413.6 ns · 0B · 0a | 462.9 ns · 0B · 0a | 106.7 ns · 0B · 0a | 3.88× | 84.31 ns · 8B · 1a | 12.39 ns · 0B · 0a | 23.28 µs · 90592B · 61a | 1.155 µs · 160B · 0a | 4.205 µs · 368B · 20a | 5.775 µs · 2448B · 88a | — | 6.076 µs · 944B · 81a |
| json-parse | 85.39 µs · 1816B · 2a | 86.49 µs · 1816B · 2a | 16.46 µs · 78056B · 591a | 5.19× | — | 3.934 µs · 4032B · 6a | — | — | 1.337 ms · 352314B · 12116a | 2.198 ms · 984459B · 24857a | — | 3.231 ms · 1874742B · 41102a |
| mandelbrot | 92.33 µs · 0B · 0a | 86.32 µs · 0B · 0a | 10.61 µs · 29728B · 223a | 8.71× | — | 6.34 µs · 0B · 0a | 903.7 µs · 292345B · 25008a | 486 µs · 169408B · 661a | 8.258 ms · 5558650B · 104191a | 1.454 ms · 324979B · 23643a | — | 1.52 ms · 365399B · 22513a |
| map-churn | 2.049 ms · 786608B · 49a | 2.05 ms · 786608B · 49a | 697.5 µs · 786608B · 49a | 2.94× | — | 697.3 µs · 19024B · 5a | — | 11.88 ms · 7213795B · 6563a | 15.32 ms · 2369294B · 176707a | — | — | 49.18 ms · 23233873B · 677427a |
| map-items | 2.965 ms · 163232B · 4228a | 2.956 ms · 163232B · 4228a | 816.9 µs · 168064B · 4484a | 3.63× | — | 360.5 µs · 57584B · 929a | 6.156 ms · 4080453B · 69972a | — | 99.33 ms · 82246964B · 954373a | 6.783 ms · 3412730B · 134876a | — | 6.806 ms · 1722609B · 138246a |
| map-iter | 2.364 ms · 58320B · 101a | 2.365 ms · 58320B · 101a | 282.2 µs · 58320B · 101a | 8.38× | — | 539.6 µs · 19024B · 5a | — | 12.56 ms · 6177875B · 26325a | 22.3 ms · 13957106B · 201529a | — | — | 5.726 ms · 942202B · 92444a |
| map-ops | 42.52 µs · 12976B · 4a | 43.04 µs · 12976B · 4a | 11.73 µs · 38128B · 172a | 3.62× | — | 11.13 µs · 4904B · 3a | — | 281.9 µs · 114327B · 198a | 374.8 µs · 66728B · 4078a | — | — | 1.081 ms · 478471B · 14853a |
| map-string | 4.34 ms · 174184B · 9244a | 4.388 ms · 174184B · 9244a | 1.911 ms · 178760B · 9460a | 2.27× | — | 1.045 ms · 52632B · 2112a | 7.524 ms · 1463601B · 126292a | 9.36 ms · 967096B · 9917a | 15.6 ms · 590594B · 59508a | 8.614 ms · 1037318B · 80210a | — | 8.874 ms · 1225893B · 91799a |
| mat-mul | 124.8 µs · 6216B · 6a | 124.4 µs · 6216B · 6a | 7.843 µs · 29344B · 166a | 15.9× | — | 5.529 µs · 6144B · 3a | 1.217 ms · 431714B · 34871a | 667.3 µs · 143168B · 478a | 1.214 ms · 61304B · 537a | 1.433 ms · 90712B · 9350a | — | 892.1 µs · 36616B · 6036a |
| md5 | 26.69 µs · 1088B · 4a | 26.91 µs · 1088B · 4a | 4.316 µs · 8528B · 131a | 6.18× | — | 3.339 µs · 1024B · 1a | — | — | 5.371 ms · 3422514B · 61835a | 1.337 ms · 254793B · 18020a | — | 1.408 ms · 330905B · 19890a |
| n-body | 230.5 µs · 504B · 14a | 232.8 µs · 504B · 14a | 13.62 µs · 71608B · 344a | 16.9× | — | 7.359 µs · 0B · 0a | 1.389 ms · 386897B · 35892a | 1.203 ms · 258913B · 2002a | 3.17 ms · 658435B · 81545a | 2.35 ms · 382714B · 34975a | — | 1.695 ms · 421217B · 19659a |
| n-queens | 140.1 µs · 120B · 6a | 157.5 µs · 120B · 6a | 32.08 µs · 24736B · 212a | 4.37× | — | 6.031 µs · 0B · 0a | 901.5 µs · 234865B · 17784a | 562.3 µs · 14424B · 63a | 1.095 ms · 7424B · 35a | 1.429 ms · 410346B · 5147a | — | 1.994 ms · 765992B · 33371a |
| naive-checksum | 80.8 µs · 0B · 0a | 58.29 µs · 0B · 0a | 8.212 µs · 6560B · 39a | 9.84× | — | 2.758 µs · 0B · 0a | 573.4 µs · 235753B · 18206a | 480.4 µs · 174768B · 682a | 845.1 µs · 155640B · 19402a | 741.4 µs · 163816B · 20409a | — | 301.7 µs · 8977B · 2071a |
| parallel-fanout | 1.166 ms · 30896B · 485a | 1.003 ms · 30840B · 483a | 369.1 µs · 30840B · 485a | 3.16× | — | 262.1 µs · 432B · 10a | 36.99 ms · 10262755B · 1271576a | 29.75 ms · 12562176B · 49071a | 52.34 ms · 10460901B · 1307575a | 43.99 ms · 10461929B · 1307592a | — | 9.734 ms · 1055899B · 262404a |
| permutation-flips | 43.45 µs · 7680B · 128a | 43.69 µs · 7680B · 128a | 13.89 µs · 31024B · 348a | 3.13× | — | 1.877 ns · 0B · 0a | 524 µs · 292857B · 9856a | 232.3 µs · 78808B · 451a | 542.7 µs · 122504B · 765a | 484.5 µs · 111976B · 2368a | — | 1.016 µs · 528B · 13a |
| ray-trace | 545.8 µs · 80B · 2a | 549 µs · 80B · 2a | 170.1 µs · 421936B · 2549a | 3.21× | — | 15.04 µs · 8064B · 336a | 2.287 ms · 943589B · 28894a | 3.697 ms · 1854832B · 27608a | 5.54 ms · 2289309B · 66018a | 10.55 ms · 6549049B · 135324a | — | 14.56 ms · 9288621B · 206766a |
| recursive-fib-20 | 434.6 µs · 0B · 0a | 436.7 µs · 0B · 0a | 44.85 µs · 0B · 0a | 9.69× | 42.76 µs · 8B · 1a | 21.48 µs · 0B · 0a | 1.77 ms · 319345B · 28655a | 2.118 ms · 704B · 2a | 2.924 ms · 4680B · 39a | 11.28 ms · 9807912B · 109494a | — | 10.77 ms · 8302659B · 192847a |
| recursive-fib-35 | 593.5 ms · 0B · 0a | 589.8 ms · 0B · 0a | 60.83 ms · 0B · 0a | 9.76× | 58.23 ms · 8B · 1a | 29.15 ms · 0B · 0a | 2.333 s · 312797136B · 39088167a | 2.895 s · 971008B · 3793a | 3.965 s · 375360B · 46373a | 15.09 s · 13378012400B · 149349929a | — | — |
| richards | 451.9 µs · 2384B · 48a | 471.1 µs · 2384B · 48a | 103.9 µs · 378328B · 2228a | 4.35× | — | 9.745 µs · 1248B · 22a | — | — | — | — | — | — |
| sieve | 9.45 µs · 1048B · 2a | 9.478 µs · 1048B · 2a | 968 ns · 1048B · 2a | 9.76× | 1.025 µs · 8B · 1a | 374 ns · 0B · 0a | 131.5 µs · 122504B · 1611a | 50.3 µs · 18416B · 44a | 83.77 µs · 1872B · 25a | 77.1 µs · 5704B · 30a | — | 79.27 µs · 4368B · 795a |
| sort-stress | 161.4 µs · 1072B · 4a | 160.9 µs · 1072B · 4a | 11.28 µs · 17824B · 134a | 14.3× | — | 5.812 µs · 1024B · 2a | 1.232 ms · 270945B · 19965a | 829.4 µs · 36567B · 365a | 1.753 ms · 49104B · 3621a | 1.77 ms · 23448B · 2034a | — | 910.2 µs · 17426B · 1706a |
| spectral-norm | 230.6 µs · 648B · 6a | 238.5 µs · 648B · 6a | 7.878 µs · 12552B · 97a | 29.3× | — | 7.045 µs · 576B · 3a | 1.885 ms · 571370B · 54822a | 1.074 ms · 234784B · 925a | 2.444 ms · 275337B · 33729a | 4.584 ms · 2457135B · 52718a | — | 4.303 ms · 2447966B · 74232a |
| string-build | 363.5 µs · 85408B · 4107a | 368.1 µs · 85408B · 4107a | 391.3 µs · 86616B · 4161a | 0.929× | — | 329.3 µs · 855888B · 5001a | 2.14 ms · 2211268B · 36101a | 2.255 ms · 1078109B · 13859a | 3.053 ms · 1147381B · 26883a | 2.383 ms · 1326242B · 24469a | — | 2.967 ms · 2360459B · 40920a |
| string-compare | 515 µs · 21136B · 1284a | 511.7 µs · 21136B · 1284a | 190.1 µs · 24160B · 1464a | 2.71× | — | 58.44 µs · 9632B · 1585a | 1.622 ms · 296282B · 20528a | 1.101 ms · 59712B · 3431a | 2.286 ms · 50744B · 3848a | 1.803 ms · 209521B · 5520a | — | 2.225 ms · 495929B · 31526a |
| struct-tree-walk | 196.8 µs · 768B · 8a | 197.9 µs · 768B · 8a | 99.99 µs · 976B · 9a | 1.97× | — | 1.881 ns · 0B · 0a | 615.3 µs · 458378B · 5114a | 1.305 ms · 818512B · 11253a | 1.054 ms · 558960B · 6149a | 3.269 ms · 2570664B · 34797a | — | 1.209 µs · 600B · 17a |
| tail-ping-pong | 16.24 µs · 0B · 0a | 16.28 µs · 0B · 0a | 440.4 ns · 0B · 0a | 36.9× | — | 891.1 ns · 0B · 0a | 102.9 µs · 106112B · 2001a | 35.62 µs · 21856B · 85a | 108.5 µs · 13984B · 1726a | 115.4 µs · 14280B · 1731a | — | 566.3 µs · 348830B · 9016a |
| tail-sum | 16.24 µs · 0B · 0a | 16.32 µs · 0B · 0a | 590.3 ns · 112B · 2a | 27.5× | — | 301.5 ns · 0B · 0a | 103.7 µs · 106112B · 2001a | 35.78 µs · 21856B · 85a | 108.4 µs · 13984B · 1726a | 115 µs · 14280B · 1731a | — | 80.44 µs · 4608B · 1017a |
| typed-array-sum | 3.275 µs · 0B · 0a | 3.27 µs · 0B · 0a | 253.2 ns · 0B · 0a | 12.9× | 257.5 ns · 8B · 1a | 1.877 ns · 0B · 0a | 42.82 µs · 94208B · 513a | 8.493 µs · 4000B · 15a | 26.66 µs · 2080B · 238a | 16.83 µs · 2496B · 246a | — | — |
| xorshift-i64 | 8.527 µs · 2104B · 5a | 8.449 µs · 2104B · 5a | 1.367 µs · 2104B · 5a | 6.24× | — | 356.2 ns · 0B · 0a | 97.75 µs · 107608B · 2188a | — | 958.1 µs · 467522B · 13755a | 380.9 µs · 199937B · 7772a | — | 98.95 µs · 13545B · 1317a |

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
