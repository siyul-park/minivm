# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.651 µs · 0B · 0a | 8.554 µs · 0B · 0a | 5.237 µs · 0B · 0a | 1.65× | — | 1.657 µs · 1024B · 128a | 34.8 µs · 96289B · 388a | 17.09 µs · 14376B · 256a | 71.37 µs · 78016B · 770a | 11.89 µs · 5712B · 266a | — | 30.41 µs · 2308B · 276a |
| any-add-fused | 5.922 ms · 0B · 0a | 5.93 ms · 0B · 0a | 145 µs · 0B · 0a | 40.9× | — | 42.84 µs · 0B · 0a | — | — | — | — | — | 14.29 ms · 1600925B · 200021a |
| any-add-split | 8.327 ms · 0B · 0a | 5.888 ms · 0B · 0a | 144.9 µs · 0B · 0a | 57.5× | — | 42.87 µs · 0B · 0a | — | — | — | — | — | 14.31 ms · 1600917B · 200021a |
| async-gather | 211.3 µs · 97400B · 429a | 212.4 µs · 97400B · 429a | 214.9 µs · 172232B · 1142a | 0.983× | — | 193 µs · 3382B · 66a | — | 1.971 ms · 7219451B · 3249a | 1.39 ms · 777242B · 9707a | 417.2 µs · 186106B · 4529a | — | 391.6 µs · 58783B · 2596a |
| binary-trees | 1.725 ms · 768B · 8a | 1.726 ms · 768B · 8a | 579.6 µs · 768B · 8a | 2.98× | — | 240.1 µs · 201936B · 8414a | 3.578 ms · 1468185B · 62877a | 10.11 ms · 6995671B · 92703a | 8.701 ms · 5198703B · 69052a | 25.69 ms · 19457592B · 280714a | — | 27.09 ms · 14926198B · 437692a |
| branch-tree | 977.7 ns · 0B · 0a | 20 ns · 0B · 0a | 102.5 ns · 0B · 0a | 9.54× | 623.6 ns · 16B · 1a | 165.1 ns · 0B · 0a | 43.81 µs · 95384B · 660a | 15.07 µs · 2464B · 9a | 25.77 µs · 1992B · 196a | 23.48 µs · 2168B · 203a | — | 20.41 µs · 1640B · 219a |
| channel-pingpong | 465 µs · 60600B · 2081a | 474.5 µs · 60600B · 2081a | 560.2 µs · 60600B · 2081a | 0.83× | — | 185.6 µs · 262B · 3a | — | — | — | — | — | 387 µs · 34963B · 3117a |
| checked-sum | 5.263 ms · 0B · 0a | 4.872 ms · 0B · 0a | 238.6 µs · 0B · 0a | 22.1× | — | 87.96 µs · 0B · 0a | 14.72 ms · 4090062B · 499991a | — | 30.43 ms · 4780620B · 597520a | 17.31 ms · 3982822B · 497781a | — | 15.78 ms · 1600978B · 200022a |
| closure-counter | 5.207 µs · 64B · 2a | 5.214 µs · 64B · 2a | 887.6 ns · 64B · 2a | 5.87× | — | 40.49 ns · 0B · 0a | 38.4 µs · 92272B · 261a | 12.7 µs · 151B · 3a | 19.03 µs · 1264B · 13a | 78.54 µs · 58312B · 659a | — | 86.53 µs · 35628B · 922a |
| coroutine-gen | 55.75 µs · 240B · 3a | 55.85 µs · 240B · 3a | 9.688 µs · 240B · 3a | 5.75× | — | 42.96 µs · 208B · 7a | — | 328.9 µs · 149936B · 649a | 605.3 µs · 330649B · 6719a | 200.4 µs · 91800B · 3646a | — | — |
| coroutine-pingpong | 149.9 µs · 672B · 6a | 157 µs · 688B · 6a | 48.44 µs · 672B · 6a | 3.09× | — | 88.83 µs · 400B · 13a | — | 739.4 µs · 299927B · 1300a | 3.012 ms · 1822977B · 27767a | 1.152 ms · 772900B · 14463a | — | — |
| fannkuch | 661.9 µs · 34608B · 1442a | 621.1 µs · 34608B · 1442a | 173.3 µs · 34608B · 1442a | 3.82× | — | 33.3 µs · 17280B · 720a | 1.926 ms · 456578B · 25621a | 1.544 ms · 443136B · 1460a | 19.34 ms · 14005348B · 164946a | 3.387 ms · 1367678B · 16944a | — | 4.724 ms · 2501411B · 88439a |
| fnv1a64 | 111.1 µs · 16400B · 2049a | 111.9 µs · 16400B · 2049a | 1.133 µs · 16400B · 2049a | 98.1× | — | 902.4 ns · 0B · 0a | 157.6 µs · 120808B · 3838a | — | 1.44 ms · 649043B · 20522a | 371.8 µs · 162921B · 7429a | — | 153.1 µs · 17282B · 2074a |
| host-call | 77.96 µs · 0B · 0a | 77.91 µs · 0B · 0a | 77.94 µs · 0B · 0a | 1× | — | 3.311 µs · 0B · 0a | 170.1 µs · 139264B · 3073a | 127.9 µs · 22536B · 1079a | 763.1 µs · 158049B · 14585a | 104.4 µs · 14920B · 1799a | — | 563.8 µs · 340635B · 9231a |
| i64-wide-fib | 25.76 ms · 2913456B · 364178a | 19.52 ms · 1942304B · 242785a | 679.7 µs · 16B · 1a | 37.9× | — | 239.7 µs · 0B · 0a | 22.96 µs · 90520B · 52a | — | 151.9 ms · 64192800B · 1942302a | 335.5 ms · 253472624B · 4248839a | — | 134.2 ms · 98686565B · 2138708a |
| indirect-recursive-fib | 1.004 ms · 0B · 0a | 1.006 ms · 0B · 0a | 60.49 µs · 0B · 0a | 16.6× | 99.05 µs · 8B · 1a | 35.35 µs · 0B · 0a | 1.876 ms · 319346B · 28655a | 1.956 ms · 703B · 2a | 2.511 ms · 4680B · 39a | 11.22 ms · 10158187B · 109494a | — | 22.28 ms · 12535905B · 372170a |
| iterative-fib | 917.4 ns · 0B · 0a | 909.3 ns · 0B · 0a | 93.71 ns · 0B · 0a | 9.79× | 83.16 ns · 8B · 1a | 11.82 ns · 0B · 0a | 23.39 µs · 90592B · 61a | 1.156 µs · 160B · 0a | 4.187 µs · 368B · 20a | 5.595 µs · 2448B · 88a | — | 6.192 µs · 944B · 81a |
| mandelbrot | 218.5 µs · 0B · 0a | 180.1 µs · 0B · 0a | 11.25 µs · 0B · 0a | 19.4× | — | 6.323 µs · 0B · 0a | 898.8 µs · 292345B · 25008a | 484.6 µs · 169408B · 661a | 8.046 ms · 5558656B · 104191a | 1.462 ms · 324979B · 23643a | — | 1.494 ms · 365399B · 22513a |
| map-churn | 2.529 ms · 786608B · 49a | 2.544 ms · 786608B · 49a | 690 µs · 786608B · 49a | 3.67× | — | 680.8 µs · 19024B · 5a | — | 11.43 ms · 7213812B · 6563a | 15.07 ms · 2369297B · 176707a | — | — | 46.63 ms · 23233880B · 677427a |
| map-items | 2.457 ms · 163232B · 4228a | 2.453 ms · 163232B · 4228a | 777.4 µs · 169984B · 4580a | 3.16× | — | 356.3 µs · 57584B · 929a | 6.064 ms · 4080459B · 69972a | — | 98.19 ms · 82247008B · 954373a | 6.759 ms · 3412833B · 134877a | — | 6.678 ms · 1722590B · 138246a |
| map-iter | 1.891 ms · 58320B · 101a | 1.887 ms · 58320B · 101a | 281.9 µs · 58320B · 101a | 6.71× | — | 542.3 µs · 19024B · 5a | — | 12.53 ms · 6177882B · 26325a | 22.19 ms · 13957131B · 201529a | — | — | 5.699 ms · 942210B · 92444a |
| map-ops | 62.75 µs · 12976B · 4a | 63.03 µs · 12976B · 4a | 12.02 µs · 12976B · 4a | 5.22× | — | 11.02 µs · 4904B · 3a | — | 279.4 µs · 114328B · 198a | 378.2 µs · 66728B · 4078a | — | — | 1.067 ms · 478471B · 14853a |
| map-string | 6.562 ms · 174184B · 9244a | 6.583 ms · 174184B · 9244a | 1.95 ms · 599832B · 12076a | 3.37× | — | 1.035 ms · 52632B · 2112a | 7.6 ms · 1463606B · 126292a | 9.227 ms · 967103B · 9917a | 15.42 ms · 590608B · 59508a | 8.524 ms · 1037328B · 80210a | — | 8.924 ms · 1225929B · 91800a |
| mat-mul | 316.7 µs · 6216B · 6a | 317.6 µs · 6216B · 6a | 8.795 µs · 6216B · 6a | 36× | — | 5.53 µs · 6144B · 3a | 1.234 ms · 431714B · 34871a | 669.4 µs · 143168B · 478a | 1.215 ms · 61304B · 537a | 1.446 ms · 90712B · 9350a | — | 905.1 µs · 36614B · 6036a |
| n-body | 492.3 µs · 504B · 14a | 406.4 µs · 504B · 14a | 18.31 µs · 504B · 14a | 26.9× | — | 7.366 µs · 0B · 0a | 1.397 ms · 386898B · 35892a | 1.211 ms · 258912B · 2002a | 3.294 ms · 658437B · 81545a | 2.384 ms · 382714B · 34975a | — | 1.698 ms · 421212B · 19659a |
| n-queens | 287 µs · 120B · 6a | 331.1 µs · 120B · 6a | 31.13 µs · 120B · 6a | 9.22× | — | 5.95 µs · 0B · 0a | 899.5 µs · 234864B · 17784a | 566.6 µs · 14423B · 63a | 1.102 ms · 7424B · 35a | 1.433 ms · 410346B · 5147a | — | 1.956 ms · 766002B · 33371a |
| naive-checksum | 190.7 µs · 0B · 0a | 108.8 µs · 0B · 0a | 8.7 µs · 0B · 0a | 21.9× | — | 2.759 µs · 0B · 0a | 582.1 µs · 235753B · 18206a | 475.4 µs · 174768B · 682a | 850.1 µs · 155640B · 19402a | 748.5 µs · 163817B · 20409a | — | 307.2 µs · 8977B · 2071a |
| parallel-fanout | 2.409 ms · 30280B · 461a | 2.416 ms · 30280B · 461a | 363.4 µs · 30280B · 461a | 6.63× | — | 262.3 µs · 432B · 10a | 37.67 ms · 10262764B · 1271576a | 30.1 ms · 12562176B · 49071a | 51.45 ms · 10460914B · 1307575a | 44.61 ms · 10461945B · 1307592a | — | 9.752 ms · 1055892B · 262404a |
| permutation-flips | 105.5 µs · 7680B · 128a | 105.7 µs · 7680B · 128a | 15.14 µs · 7680B · 128a | 6.96× | — | 1.876 ns · 0B · 0a | 527.3 µs · 292857B · 9856a | 233 µs · 78808B · 451a | 539.4 µs · 122504B · 765a | 488.5 µs · 111976B · 2368a | — | 1.044 µs · 528B · 13a |
| recursive-fib-20 | 608.4 µs · 0B · 0a | 614.8 µs · 0B · 0a | 47.49 µs · 0B · 0a | 12.8× | 42.74 µs · 8B · 1a | 21.41 µs · 0B · 0a | 1.769 ms · 319345B · 28655a | 2.135 ms · 704B · 2a | 2.947 ms · 4680B · 39a | 11.38 ms · 9807910B · 109494a | — | 10.68 ms · 8302677B · 192848a |
| recursive-fib-35 | 823.9 ms · 0B · 0a | 837.5 ms · 0B · 0a | 63.82 ms · 0B · 0a | 12.9× | 58.23 ms · 8B · 1a | 29.23 ms · 0B · 0a | 2.326 s · 312797184B · 39088167a | 2.945 s · 971008B · 3793a | 3.982 s · 375360B · 46373a | 15.36 s · 13378018912B · 149349988a | — | — |
| sieve | 15.5 µs · 1048B · 2a | 15.69 µs · 1048B · 2a | 911.1 ns · 1048B · 2a | 17× | 1.02 µs · 8B · 1a | 352.9 ns · 0B · 0a | 135 µs · 122504B · 1611a | 51.02 µs · 18416B · 44a | 83.68 µs · 1872B · 25a | 77.58 µs · 5704B · 30a | — | 80.71 µs · 4368B · 795a |
| sort-stress | 392.6 µs · 5136B · 512a | 377.8 µs · 5136B · 512a | 12.63 µs · 5136B · 512a | 31.1× | — | 5.86 µs · 1024B · 2a | 1.214 ms · 270945B · 19965a | 834.4 µs · 36568B · 365a | 1.791 ms · 49104B · 3621a | 1.795 ms · 23448B · 2034a | — | 914.3 µs · 17425B · 1706a |
| spectral-norm | 414.8 µs · 648B · 6a | 341.3 µs · 648B · 6a | 8.19 µs · 648B · 6a | 50.6× | — | 7.067 µs · 576B · 3a | 1.839 ms · 571370B · 54822a | 1.076 ms · 234784B · 925a | 2.425 ms · 275337B · 33729a | 4.622 ms · 2457133B · 52718a | — | 4.078 ms · 2447980B · 74232a |
| string-build | 593.8 µs · 85408B · 4107a | 577.8 µs · 85408B · 4107a | 467.5 µs · 85408B · 4107a | 1.27× | — | 364.4 µs · 855888B · 5001a | 2.271 ms · 2211269B · 36101a | 2.28 ms · 1078111B · 13859a | 3.128 ms · 1147383B · 26883a | 2.417 ms · 1326243B · 24469a | — | 2.893 ms · 2360466B · 40920a |
| string-compare | 1.016 ms · 21136B · 1284a | 1.01 ms · 21136B · 1284a | 192.9 µs · 21136B · 1284a | 5.26× | — | 56.77 µs · 9632B · 1585a | 1.639 ms · 296281B · 20528a | 1.1 ms · 59712B · 3431a | 2.294 ms · 50744B · 3848a | 1.811 ms · 209521B · 5520a | — | 2.231 ms · 495928B · 31526a |
| struct-tree-walk | 260.4 µs · 768B · 8a | 260.8 µs · 768B · 8a | 106 µs · 768B · 8a | 2.46× | — | 1.888 ns · 0B · 0a | 633.7 µs · 458378B · 5114a | 1.318 ms · 818512B · 11253a | 1.071 ms · 558962B · 6149a | 3.269 ms · 2570668B · 34797a | — | 1.176 µs · 600B · 17a |
| tail-ping-pong | 21.9 µs · 0B · 0a | 21.81 µs · 0B · 0a | 463.6 ns · 0B · 0a | 47.2× | — | 890.9 ns · 0B · 0a | 104.6 µs · 106112B · 2001a | 35.66 µs · 21856B · 85a | 108.1 µs · 13984B · 1726a | 114.7 µs · 14280B · 1731a | — | 543.2 µs · 348830B · 9016a |
| tail-sum | 21.87 µs · 0B · 0a | 21.86 µs · 0B · 0a | 657.1 ns · 0B · 0a | 33.3× | — | 300.8 ns · 0B · 0a | 103.9 µs · 106112B · 2001a | 35.56 µs · 21855B · 85a | 109.2 µs · 13984B · 1726a | 113.7 µs · 14280B · 1731a | — | 83.01 µs · 4608B · 1017a |
| typed-array-sum | 5.846 µs · 0B · 0a | 5.855 µs · 0B · 0a | 278.8 ns · 0B · 0a | 21× | 257.1 ns · 8B · 1a | 1.876 ns · 0B · 0a | 43.93 µs · 94208B · 513a | 8.38 µs · 4000B · 15a | 26.6 µs · 2080B · 238a | 16.78 µs · 2496B · 246a | — | — |
| xorshift-i64 | 101.2 µs · 18424B · 2046a | 100.7 µs · 18424B · 2046a | 1.289 µs · 18424B · 2046a | 78.5× | — | 360.3 ns · 0B · 0a | 98.21 µs · 107608B · 2188a | — | 952 µs · 467522B · 13755a | 393.8 µs · 199938B · 7772a | — | 100.4 µs · 13545B · 1317a |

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
