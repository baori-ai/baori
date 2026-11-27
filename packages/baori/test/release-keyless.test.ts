import assert from 'node:assert/strict'
import { createHash, createPrivateKey, createPublicKey, sign, X509Certificate } from 'node:crypto'
import { existsSync, readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { loadTrustedRoot, verifyKeyless, type PayloadType } from '@baori/contract/signing'

import { releaseCommand } from '../src/cli/release/release-command.js'
import { keep } from './cli-support.js'
import { commandSeams, shopProject, type Scratch } from './release/release-projects.js'
import { fixedClock, testKey } from './release/release-support.js'

/**
 * Recorded answers of a fake Fulcio: its CA and leaf certificates (with an SCT from a fake CT log) for one fixed
 * ephemeral key, issued at the fixed clock; the key of a fake Rekor; and the trusted root naming all three. Rekor's
 * answer is computed per entry below, because it covers the signature.
 */
interface Recorded {
  readonly root: string
  readonly ca: string
  readonly fakeRekorPkcs8: string
  readonly fakeSignerPkcs8: string
  readonly leaves: Readonly<Record<Leaf, string>>
}
type Leaf = 'github' | 'gitlab' | 'wrongIssuer' | 'wrongRepo' | 'expired' | 'otherCommit'
const recorded = JSON.parse(
  '{"root":"eyJzZXJpYWwiOjEsImV4cGlyZXNfYXQiOiIyMDI3LTExLTI1VDAwOjAwOjAwWiIsInNpZ25lcnMiOlt7ImtleWlkIjoiZmFrZS1yb290LXNpZ25lciIsInNjaGVtZSI6ImVjZHNhLXAyNTYtc2hhMjU2IiwicHVibGljX2tleSI6Ii0tLS0tQkVHSU4gUFVCTElDIEtFWS0tLS0tXG5NRmt3RXdZSEtvWkl6ajBDQVFZSUtvWkl6ajBEQVFjRFFnQUVvcjc3VVoxTFd5Um5xd2IvbjdUMEQwZi9POGp4XG43VHNNRWZoQ1JFL0dvSjRCaDFvdWhMNFNNNktUWXRMZWxUQmgzejlvbkFUa05NVVJMaGVJNUI1NEN3PT1cbi0tLS0tRU5EIFBVQkxJQyBLRVktLS0tLVxuIn1dLCJzaWdzdG9yZV90cnVzdGVkX3Jvb3QiOnsibWVkaWFUeXBlIjoiYXBwbGljYXRpb24vdm5kLmRldi5zaWdzdG9yZS50cnVzdGVkcm9vdCtqc29uO3ZlcnNpb249MC4xIiwidGxvZ3MiOlt7ImJhc2VVcmwiOiJodHRwczovL3Jla29yLmZha2UudGVzdCIsImhhc2hBbGdvcml0aG0iOiJTSEEyXzI1NiIsInB1YmxpY0tleSI6eyJyYXdCeXRlcyI6Ik1Ga3dFd1lIS29aSXpqMENBUVlJS29aSXpqMERBUWNEUWdBRTVkZXlML3NyMC9BZk95d2pXMFN1dWVGNGw3aTMyVE9aNjQ4SytKZzNPV0ZHRWJLOU5mbjdHbU53Vm0yd1J2REZ3dk1vbG1YWnhoYnZYNWhoSUxzR2p3PT0iLCJrZXlEZXRhaWxzIjoiUEtJWF9FQ0RTQV9QMjU2X1NIQV8yNTYiLCJ2YWxpZEZvciI6eyJzdGFydCI6IjIwMjYtMDEtMDFUMDA6MDA6MDAuMDAwWiJ9fSwibG9nSWQiOnsia2V5SWQiOiJaVTcvd0cyR3hEMW00VVlYTE04eHY3Z0luMUlSRVNhcjVKelpjZjlQRFdrPSJ9fV0sImNlcnRpZmljYXRlQXV0aG9yaXRpZXMiOlt7InN1YmplY3QiOnsib3JnYW5pemF0aW9uIjoic2lnc3RvcmUuZGV2IiwiY29tbW9uTmFtZSI6InNpZ3N0b3JlIn0sInVyaSI6Imh0dHBzOi8vZnVsY2lvLmZha2UudGVzdCIsImNlcnRDaGFpbiI6eyJjZXJ0aWZpY2F0ZXMiOlt7InJhd0J5dGVzIjoiTUlJQmhUQ0NBU3VnQXdJQkFnSUJBVEFLQmdncWhrak9QUVFEQWpBcU1SVXdFd1lEVlFRS0RBeHphV2R6ZEc5eVpTNWtaWFl4RVRBUEJnTlZCQU1NQ0hOcFozTjBiM0psTUI0WERUSTJNREV3TVRBd01EQXdNRm9YRFRNMk1ERXdNVEF3TURBd01Gb3dLakVWTUJNR0ExVUVDZ3dNYzJsbmMzUnZjbVV1WkdWMk1SRXdEd1lEVlFRRERBaHphV2R6ZEc5eVpUQlpNQk1HQnlxR1NNNDlBZ0VHQ0NxR1NNNDlBd0VIQTBJQUJOdGdyeXNEU1lZWkZHclRWK3E3dW5hM3FHOXJtaXcxK2NGd0pzUElIQ3VSZzkvTnNNbW9WQTZlZmxxQllrYlBnTTJEbEJ4WXM5eDFZQWZsaDRiMStrcWpRakJBTUE0R0ExVWREd0VCL3dRRUF3SUJCakFQQmdOVkhSTUJBZjhFQlRBREFRSC9NQjBHQTFVZERnUVdCQlRRTUpJWXdTRDFrWkJCRnhaRWlyZkFSbnYxUHpBS0JnZ3Foa2pPUFFRREFnTklBREJGQWlCeU1YUFBmcmRiY1NteVRRTmgxSzA4Z2FNVWRUTDJtWE1xRms3RFZmV3VlUUloQU8rYkhzejRvT2VOMU9QL2ZjVGpUUDEvUkdMdUdiREhKOTE1Nk91K21nWngifV19LCJ2YWxpZEZvciI6eyJzdGFydCI6IjIwMjYtMDEtMDFUMDA6MDA6MDAuMDAwWiJ9fV0sImN0bG9ncyI6W3siYmFzZVVybCI6Imh0dHBzOi8vY3RmZS5mYWtlLnRlc3QiLCJoYXNoQWxnb3JpdGhtIjoiU0hBMl8yNTYiLCJwdWJsaWNLZXkiOnsicmF3Qnl0ZXMiOiJNRmt3RXdZSEtvWkl6ajBDQVFZSUtvWkl6ajBEQVFjRFFnQUVsYmRxTndXUGJFanFXT0k0TDhUYWVUM1VZMGZSVU1YQ3orYzBOdURTSUJXZ1ZTQjJ4dkFGSHR4a29QYVdiSlRDTlNEa3BSU1UxUWJ4L1hLbzRxL1Jvdz09Iiwia2V5RGV0YWlscyI6IlBLSVhfRUNEU0FfUDI1Nl9TSEFfMjU2IiwidmFsaWRGb3IiOnsic3RhcnQiOiIyMDI2LTAxLTAxVDAwOjAwOjAwLjAwMFoifX0sImxvZ0lkIjp7ImtleUlkIjoiTVNINkg2OWNHN1pvUVpDci9saHpwRWhuK0t5c3VadDZJdk5IZkVjSFEvdz0ifX1dLCJ0aW1lc3RhbXBBdXRob3JpdGllcyI6W119fQ==","ca":"MIIBhTCCASugAwIBAgIBATAKBggqhkjOPQQDAjAqMRUwEwYDVQQKDAxzaWdzdG9yZS5kZXYxETAPBgNVBAMMCHNpZ3N0b3JlMB4XDTI2MDEwMTAwMDAwMFoXDTM2MDEwMTAwMDAwMFowKjEVMBMGA1UECgwMc2lnc3RvcmUuZGV2MREwDwYDVQQDDAhzaWdzdG9yZTBZMBMGByqGSM49AgEGCCqGSM49AwEHA0IABNtgrysDSYYZFGrTV+q7una3qG9rmiw1+cFwJsPIHCuRg9/NsMmoVA6eflqBYkbPgM2DlBxYs9x1YAflh4b1+kqjQjBAMA4GA1UdDwEB/wQEAwIBBjAPBgNVHRMBAf8EBTADAQH/MB0GA1UdDgQWBBTQMJIYwSD1kZBBFxZEirfARnv1PzAKBggqhkjOPQQDAgNIADBFAiByMXPPfrdbcSmyTQNh1K08gaMUdTL2mXMqFk7DVfWueQIhAO+bHsz4oOeN1OP/fcTjTP1/RGLuGbDHJ9156Ou+mgZx","fakeRekorPkcs8":"MIGHAgEAMBMGByqGSM49AgEGCCqGSM49AwEHBG0wawIBAQQgOwxmum3PMAu/Fcw90xJzR19yeVgwHHWvr2EHJuXGd7ihRANCAATl17Iv+yvT8B87LCNbRK654XiXuLfZM5nrjwr4mDc5YUYRsr01+fsaY3BWbbBG8MXC8yiWZdnGFu9fmGEguwaP","fakeSignerPkcs8":"MIGHAgEAMBMGByqGSM49AgEGCCqGSM49AwEHBG0wawIBAQQgcxIVXwlZSFGX6t6u93tqVeHZPJYE7tUbFIFO8unz4bqhRANCAASycXuOBuLVEkYFbNhZjeAsMg8m7EVDuvqxDeGItD2vZfzZsz7E+MLxBFi5YXnSyL31wrZm2LK9nC9mZxuVfWk+","leaves":{"github":"MIIELzCCA9WgAwIBAgIQWzrV9oS8xzF2GRtlXiI0fzAKBggqhkjOPQQDAjAqMRUwEwYDVQQKDAxzaWdzdG9yZS5kZXYxETAPBgNVBAMMCHNpZ3N0b3JlMB4XDTI2MTEyNjA5NTkwMFoXDTI2MTEyNjEwMDkwMFowADBZMBMGByqGSM49AgEGCCqGSM49AwEHA0IABLJxe44G4tUSRgVs2FmN4CwyDybsRUO6+rEN4Yi0Pa9l/NmzPsT4wvEEWLlhedLIvfXCtmbYsr2cL2ZnG5V9aT6jggMFMIIDATAOBgNVHQ8BAf8EBAMCB4AwEwYDVR0lBAwwCgYIKwYBBQUHAwMwHwYDVR0jBBgwFoAU0DCSGMEg9ZGQQRcWRIq3wEZ79T8wYQYDVR0RAQH/BFcwVYZTaHR0cHM6Ly9naXRodWIuY29tL2FjbWUvcmVmdW5kLWhlbHBlci8uZ2l0aHViL3dvcmtmbG93cy9yZWxlYXNlLnltbEByZWZzL2hlYWRzL21haW4wOwYKKwYBBAGDvzABCAQtDCtodHRwczovL3Rva2VuLmFjdGlvbnMuZ2l0aHVidXNlcmNvbnRlbnQuY29tMGMGCisGAQQBg78wAQkEVQxTaHR0cHM6Ly9naXRodWIuY29tL2FjbWUvcmVmdW5kLWhlbHBlci8uZ2l0aHViL3dvcmtmbG93cy9yZWxlYXNlLnltbEByZWZzL2hlYWRzL21haW4wNQYKKwYBBAGDvzABDAQnDCVodHRwczovL2dpdGh1Yi5jb20vYWNtZS9yZWZ1bmQtaGVscGVyMBkGCisGAQQBg78wAQ8ECwwJNDk1NTc0NTU1MBgGCisGAQQBg78wAREECgwINzEwOTYzNTMwYwYKKwYBBAGDvzABEgRVDFNodHRwczovL2dpdGh1Yi5jb20vYWNtZS9yZWZ1bmQtaGVscGVyLy5naXRodWIvd29ya2Zsb3dzL3JlbGVhc2UueW1sQHJlZnMvaGVhZHMvbWFpbjBXBgorBgEEAYO/MAEVBEkMR2h0dHBzOi8vZ2l0aHViLmNvbS9hY21lL3JlZnVuZC1oZWxwZXIvYWN0aW9ucy9ydW5zLzEyMzQ1Njc4OS9hdHRlbXB0cy8xMIGJBgorBgEEAdZ5AgQCBHsEeQB3AHUAMSH6H69cG7ZoQZCr/lhzpEhn+KysuZt6IvNHfEcHQ/wAAAGiF0w1AAAABAMARjBEAiAps3p0ue7nAoio4zC0wNlKvAjOMEJ41TAFiHQB/3JZWgIgT+xegbV7CG24yqyUtl8tMxaIePX/7DcKnPvxDLXTpIswCgYIKoZIzj0EAwIDSAAwRQIhAMEeYYigx+d3zJSWXbuFoiXFzsxIBTKpd7Jyug43A1teAiBF90JZU4UVUVM8Ir72CjiaZYRJSsTCJWclgbKxkXP8UQ==","gitlab":"MIID0DCCA3WgAwIBAgIQYJIe5d1e9nahcxsGrlCC+DAKBggqhkjOPQQDAjAqMRUwEwYDVQQKDAxzaWdzdG9yZS5kZXYxETAPBgNVBAMMCHNpZ3N0b3JlMB4XDTI2MTEyNjA5NTkwMFoXDTI2MTEyNjEwMDkwMFowADBZMBMGByqGSM49AgEGCCqGSM49AwEHA0IABLJxe44G4tUSRgVs2FmN4CwyDybsRUO6+rEN4Yi0Pa9l/NmzPsT4wvEEWLlhedLIvfXCtmbYsr2cL2ZnG5V9aT6jggKlMIICoTAOBgNVHQ8BAf8EBAMCB4AwEwYDVR0lBAwwCgYIKwYBBQUHAwMwHwYDVR0jBBgwFoAU0DCSGMEg9ZGQQRcWRIq3wEZ79T8wUwYDVR0RAQH/BEkwR4ZFaHR0cHM6Ly9naXRsYWIuY29tL2FjbWUvcmVmdW5kLWhlbHBlci8vLmdpdGxhYi1jaS55bWxAcmVmcy9oZWFkcy9tYWluMCIGCisGAQQBg78wAQgEFAwSaHR0cHM6Ly9naXRsYWIuY29tMFUGCisGAQQBg78wAQkERwxFaHR0cHM6Ly9naXRsYWIuY29tL2FjbWUvcmVmdW5kLWhlbHBlci8vLmdpdGxhYi1jaS55bWxAcmVmcy9oZWFkcy9tYWluMDUGCisGAQQBg78wAQwEJwwlaHR0cHM6Ly9naXRsYWIuY29tL2FjbWUvcmVmdW5kLWhlbHBlcjAUBgorBgEEAYO/MAEPBAYMBDQyNDIwEgYKKwYBBAGDvzABEQQEDAI3NzBVBgorBgEEAYO/MAESBEcMRWh0dHBzOi8vZ2l0bGFiLmNvbS9hY21lL3JlZnVuZC1oZWxwZXIvLy5naXRsYWItY2kueW1sQHJlZnMvaGVhZHMvbWFpbjBDBgorBgEEAYO/MAEVBDUMM2h0dHBzOi8vZ2l0bGFiLmNvbS9hY21lL3JlZnVuZC1oZWxwZXIvLS9qb2JzLzk4NzY1NDCBiwYKKwYBBAHWeQIEAgR9BHsAeQB3ADEh+h+vXBu2aEGQq/5Yc6RIZ/isrLmbeiLzR3xHB0P8AAABohdMNQAAAAQDAEgwRgIhAOWag4OG9ljJtouvYiZcUAmpNjBTeRSw7HO50csyqI1lAiEA88+U3ApqPvHZzkoxDbXc9JZrh1m/5NjdqpT1pNmk9xcwCgYIKoZIzj0EAwIDSQAwRgIhALYAhFvCkFcToOrMUyQPynumIpXCXAuOKOHN7qMxuQgTAiEAq2cVod7N4ZycqrUWeP3IZ9x6MYzz6mzgY/3+gkVlWkI=","wrongIssuer":"MIIEKjCCA8+gAwIBAgIQQyabux6gwa2f2bykYYjvzDAKBggqhkjOPQQDAjAqMRUwEwYDVQQKDAxzaWdzdG9yZS5kZXYxETAPBgNVBAMMCHNpZ3N0b3JlMB4XDTI2MTEyNjA5NTkwMFoXDTI2MTEyNjEwMDkwMFowADBZMBMGByqGSM49AgEGCCqGSM49AwEHA0IABLJxe44G4tUSRgVs2FmN4CwyDybsRUO6+rEN4Yi0Pa9l/NmzPsT4wvEEWLlhedLIvfXCtmbYsr2cL2ZnG5V9aT6jggL/MIIC+zAOBgNVHQ8BAf8EBAMCB4AwEwYDVR0lBAwwCgYIKwYBBQUHAwMwHwYDVR0jBBgwFoAU0DCSGMEg9ZGQQRcWRIq3wEZ79T8wYQYDVR0RAQH/BFcwVYZTaHR0cHM6Ly9naXRodWIuY29tL2FjbWUvcmVmdW5kLWhlbHBlci8uZ2l0aHViL3dvcmtmbG93cy9yZWxlYXNlLnltbEByZWZzL2hlYWRzL21haW4wNAYKKwYBBAGDvzABCAQmDCRodHRwczovL3Rva2VuLmFjdGlvbnMuZWxzZXdoZXJlLnRlc3QwYwYKKwYBBAGDvzABCQRVDFNodHRwczovL2dpdGh1Yi5jb20vYWNtZS9yZWZ1bmQtaGVscGVyLy5naXRodWIvd29ya2Zsb3dzL3JlbGVhc2UueW1sQHJlZnMvaGVhZHMvbWFpbjA1BgorBgEEAYO/MAEMBCcMJWh0dHBzOi8vZ2l0aHViLmNvbS9hY21lL3JlZnVuZC1oZWxwZXIwGQYKKwYBBAGDvzABDwQLDAk0OTU1NzQ1NTUwGAYKKwYBBAGDvzABEQQKDAg3MTA5NjM1MzBjBgorBgEEAYO/MAESBFUMU2h0dHBzOi8vZ2l0aHViLmNvbS9hY21lL3JlZnVuZC1oZWxwZXIvLmdpdGh1Yi93b3JrZmxvd3MvcmVsZWFzZS55bWxAcmVmcy9oZWFkcy9tYWluMFcGCisGAQQBg78wARUESQxHaHR0cHM6Ly9naXRodWIuY29tL2FjbWUvcmVmdW5kLWhlbHBlci9hY3Rpb25zL3J1bnMvMTIzNDU2Nzg5L2F0dGVtcHRzLzEwgYoGCisGAQQB1nkCBAIEfAR6AHgAdgAxIfofr1wbtmhBkKv+WHOkSGf4rKy5m3oi80d8RwdD/AAAAaIXTDUAAAAEAwBHMEUCIHE7+Z/k/Ks5tl5weJDJROEbIeyJYkV13Fkre5jqKK9WAiEA5VkXpcYUtUVuRq/ROWoIeIG+N9AiqkRoSRConjShnH4wCgYIKoZIzj0EAwIDSQAwRgIhANjbJa+FWJzu4xINyORyzrfBk1puPij49BFi7pfYQpNnAiEA42qL03nKanc9v9LhSZXU+WfJ5T1TZusygqH1vcZC6ec=","wrongRepo":"MIIEJzCCA86gAwIBAgIQWzrV9oS8xzF2GRtlXiI0fzAKBggqhkjOPQQDAjAqMRUwEwYDVQQKDAxzaWdzdG9yZS5kZXYxETAPBgNVBAMMCHNpZ3N0b3JlMB4XDTI2MTEyNjA5NTkwMFoXDTI2MTEyNjEwMDkwMFowADBZMBMGByqGSM49AgEGCCqGSM49AwEHA0IABLJxe44G4tUSRgVs2FmN4CwyDybsRUO6+rEN4Yi0Pa9l/NmzPsT4wvEEWLlhedLIvfXCtmbYsr2cL2ZnG5V9aT6jggL+MIIC+jAOBgNVHQ8BAf8EBAMCB4AwEwYDVR0lBAwwCgYIKwYBBQUHAwMwHwYDVR0jBBgwFoAU0DCSGMEg9ZGQQRcWRIq3wEZ79T8wYQYDVR0RAQH/BFcwVYZTaHR0cHM6Ly9naXRodWIuY29tL2FjbWUvcmVmdW5kLWhlbHBlci8uZ2l0aHViL3dvcmtmbG93cy9yZWxlYXNlLnltbEByZWZzL2hlYWRzL21haW4wOwYKKwYBBAGDvzABCAQtDCtodHRwczovL3Rva2VuLmFjdGlvbnMuZ2l0aHVidXNlcmNvbnRlbnQuY29tMGMGCisGAQQBg78wAQkEVQxTaHR0cHM6Ly9naXRodWIuY29tL2FjbWUvcmVmdW5kLWhlbHBlci8uZ2l0aHViL3dvcmtmbG93cy9yZWxlYXNlLnltbEByZWZzL2hlYWRzL21haW4wNQYKKwYBBAGDvzABDAQnDCVodHRwczovL2dpdGh1Yi5jb20vYWNtZS9yZWZ1bmQtaGVscGVyMBEGCisGAQQBg78wAQ8EAwwBMTAYBgorBgEEAYO/MAERBAoMCDcxMDk2MzUzMGMGCisGAQQBg78wARIEVQxTaHR0cHM6Ly9naXRodWIuY29tL2FjbWUvcmVmdW5kLWhlbHBlci8uZ2l0aHViL3dvcmtmbG93cy9yZWxlYXNlLnltbEByZWZzL2hlYWRzL21haW4wVwYKKwYBBAGDvzABFQRJDEdodHRwczovL2dpdGh1Yi5jb20vYWNtZS9yZWZ1bmQtaGVscGVyL2FjdGlvbnMvcnVucy8xMjM0NTY3ODkvYXR0ZW1wdHMvMTCBigYKKwYBBAHWeQIEAgR8BHoAeAB2ADEh+h+vXBu2aEGQq/5Yc6RIZ/isrLmbeiLzR3xHB0P8AAABohdMNQAAAAQDAEcwRQIhAICfP2Wc8IpRpDzYBUm95KuaZceWXLLLKO4lvJtgHSrEAiAJZ6rWluWtAcx7jZbeifqY+mnUDXGaDsSwV95V+oEbWDAKBggqhkjOPQQDAgNHADBEAiAbDKXauDWsicgyE75W03htwiU8CDyjINymFpuuvELJZwIgG8CU+I7+JzN/iHwgobVdL8tY9mcZiga511O5GH86b9g=","expired":"MIIEMTCCA9agAwIBAgIRAPqO96iUFBN/GC3wh1MUGt0wCgYIKoZIzj0EAwIwKjEVMBMGA1UECgwMc2lnc3RvcmUuZGV2MREwDwYDVQQDDAhzaWdzdG9yZTAeFw0yNjExMjYwOTU5MDBaFw0yNjExMjYwOTU5NTlaMAAwWTATBgcqhkjOPQIBBggqhkjOPQMBBwNCAASycXuOBuLVEkYFbNhZjeAsMg8m7EVDuvqxDeGItD2vZfzZsz7E+MLxBFi5YXnSyL31wrZm2LK9nC9mZxuVfWk+o4IDBTCCAwEwDgYDVR0PAQH/BAQDAgeAMBMGA1UdJQQMMAoGCCsGAQUFBwMDMB8GA1UdIwQYMBaAFNAwkhjBIPWRkEEXFkSKt8BGe/U/MGEGA1UdEQEB/wRXMFWGU2h0dHBzOi8vZ2l0aHViLmNvbS9hY21lL3JlZnVuZC1oZWxwZXIvLmdpdGh1Yi93b3JrZmxvd3MvcmVsZWFzZS55bWxAcmVmcy9oZWFkcy9tYWluMDsGCisGAQQBg78wAQgELQwraHR0cHM6Ly90b2tlbi5hY3Rpb25zLmdpdGh1YnVzZXJjb250ZW50LmNvbTBjBgorBgEEAYO/MAEJBFUMU2h0dHBzOi8vZ2l0aHViLmNvbS9hY21lL3JlZnVuZC1oZWxwZXIvLmdpdGh1Yi93b3JrZmxvd3MvcmVsZWFzZS55bWxAcmVmcy9oZWFkcy9tYWluMDUGCisGAQQBg78wAQwEJwwlaHR0cHM6Ly9naXRodWIuY29tL2FjbWUvcmVmdW5kLWhlbHBlcjAZBgorBgEEAYO/MAEPBAsMCTQ5NTU3NDU1NTAYBgorBgEEAYO/MAERBAoMCDcxMDk2MzUzMGMGCisGAQQBg78wARIEVQxTaHR0cHM6Ly9naXRodWIuY29tL2FjbWUvcmVmdW5kLWhlbHBlci8uZ2l0aHViL3dvcmtmbG93cy9yZWxlYXNlLnltbEByZWZzL2hlYWRzL21haW4wVwYKKwYBBAGDvzABFQRJDEdodHRwczovL2dpdGh1Yi5jb20vYWNtZS9yZWZ1bmQtaGVscGVyL2FjdGlvbnMvcnVucy8xMjM0NTY3ODkvYXR0ZW1wdHMvMTCBiQYKKwYBBAHWeQIEAgR7BHkAdwB1ADEh+h+vXBu2aEGQq/5Yc6RIZ/isrLmbeiLzR3xHB0P8AAABohdMNQAAAAQDAEYwRAIgW1bpaba7FDUNDGEGT4oFCb+Ly6jIHMc2K7Os18ZgLdsCIBxalxMZhick0BmDTn0QbTsIV+DzkoHvldvoHWQWepKmMAoGCCqGSM49BAMCA0kAMEYCIQCK6rvTRKiZCIn8NtB4tUX0n0QnYbpcpDRhYXR45BwVdwIhAJM9yaOWuy27RHeBBkKE9RTQ9tAWy1jrgdU19dN++P5H","otherCommit":"MIIEajCCBBCgAwIBAgIQWzrV9oS8xzF2GRtlXiI0fzAKBggqhkjOPQQDAjAqMRUwEwYDVQQKDAxzaWdzdG9yZS5kZXYxETAPBgNVBAMMCHNpZ3N0b3JlMB4XDTI2MTEyNjA5NTkwMFoXDTI2MTEyNjEwMDkwMFowADBZMBMGByqGSM49AgEGCCqGSM49AwEHA0IABLJxe44G4tUSRgVs2FmN4CwyDybsRUO6+rEN4Yi0Pa9l/NmzPsT4wvEEWLlhedLIvfXCtmbYsr2cL2ZnG5V9aT6jggNAMIIDPDAOBgNVHQ8BAf8EBAMCB4AwEwYDVR0lBAwwCgYIKwYBBQUHAwMwHwYDVR0jBBgwFoAU0DCSGMEg9ZGQQRcWRIq3wEZ79T8wYQYDVR0RAQH/BFcwVYZTaHR0cHM6Ly9naXRodWIuY29tL2FjbWUvcmVmdW5kLWhlbHBlci8uZ2l0aHViL3dvcmtmbG93cy9yZWxlYXNlLnltbEByZWZzL2hlYWRzL21haW4wOwYKKwYBBAGDvzABCAQtDCtodHRwczovL3Rva2VuLmFjdGlvbnMuZ2l0aHVidXNlcmNvbnRlbnQuY29tMGMGCisGAQQBg78wAQkEVQxTaHR0cHM6Ly9naXRodWIuY29tL2FjbWUvcmVmdW5kLWhlbHBlci8uZ2l0aHViL3dvcmtmbG93cy9yZWxlYXNlLnltbEByZWZzL2hlYWRzL21haW4wNQYKKwYBBAGDvzABDAQnDCVodHRwczovL2dpdGh1Yi5jb20vYWNtZS9yZWZ1bmQtaGVscGVyMDgGCisGAQQBg78wAQ0EKgwoMDAwMDAwMDAwMDAwMDAwMDAwMDAwMDAwMDAwMDAwMDAwMDAwMDAwMDAZBgorBgEEAYO/MAEPBAsMCTQ5NTU3NDU1NTAYBgorBgEEAYO/MAERBAoMCDcxMDk2MzUzMGMGCisGAQQBg78wARIEVQxTaHR0cHM6Ly9naXRodWIuY29tL2FjbWUvcmVmdW5kLWhlbHBlci8uZ2l0aHViL3dvcmtmbG93cy9yZWxlYXNlLnltbEByZWZzL2hlYWRzL21haW4wVwYKKwYBBAGDvzABFQRJDEdodHRwczovL2dpdGh1Yi5jb20vYWNtZS9yZWZ1bmQtaGVscGVyL2FjdGlvbnMvcnVucy8xMjM0NTY3ODkvYXR0ZW1wdHMvMTCBigYKKwYBBAHWeQIEAgR8BHoAeAB2ADEh+h+vXBu2aEGQq/5Yc6RIZ/isrLmbeiLzR3xHB0P8AAABohdMNQAAAAQDAEcwRQIhAL9bX3bfHMis6kUXD7kRU/0eAgd/7yLJmgr9DY3Vp8RGAiBBXEsVeh5+lIaJFuoKX+6lw2TprLx1gVm3zfjq4DbARTAKBggqhkjOPQQDAgNIADBFAiAd2oW4sYQOJv0R2riJV2sugjiHnmwv16hqdL5mVJmgeAIhAMPgg9VljDWYX5mpDtuOZWGwzOYj1OEQpvskUi2lMajL"}}',
) as Recorded

const der = (b64: string): Buffer => Buffer.from(b64, 'base64')
const pkcs8 = (b64: string) => createPrivateKey({ key: der(b64), format: 'der', type: 'pkcs8' })
const pemOf = (b64: string): string => new X509Certificate(der(b64)).toString()
const rekorKey = pkcs8(recorded.fakeRekorPkcs8)
const rekorSpki = createPublicKey(rekorKey).export({ type: 'spki', format: 'der' })
const sha256 = (...parts: Buffer[]): Buffer =>
  parts.reduce((hash, part) => hash.update(part), createHash('sha256')).digest()
const signed = (data: string): Buffer =>
  sign('sha256', Buffer.from(data), { key: rekorKey, dsaEncoding: 'der' })
const canonical = (value: unknown): string => {
  if (Array.isArray(value)) return `[${value.map(canonical).join(',')}]`
  if (typeof value !== 'object' || value === null) return JSON.stringify(value)
  const node = value as Record<string, unknown>
  const keys = Object.keys(node).sort()
  return `{${keys.map((key) => `${JSON.stringify(key)}:${canonical(node[key])}`).join(',')}}`
}
const hex = (bytes: Buffer): string => bytes.toString('hex')

type Behaviour = 'timeout' | 'timeout-logged' | 'refused' | number
interface FakeOptions {
  readonly leaf: Leaf
  readonly fulcio?: Behaviour[]
  readonly rekor?: Behaviour[]
  readonly dropProof?: boolean
}
interface Proposed {
  readonly envelope: string
  readonly verifiers: string[]
}

const answer = (status: number, body: unknown, location = ''): Response =>
  new Response(JSON.stringify(body), { status, headers: { location } })
const timeout = (): Error => Object.assign(new Error('timed out'), { name: 'TimeoutError' })

/** A Rekor v1 entry for the proposed dsse content: SET, inclusion proof in a tree of two and signed checkpoint. */
function entryOf({ envelope, verifiers }: Proposed, dropProof: boolean) {
  const parsed = JSON.parse(envelope) as { payload: string; signatures: { sig: string }[] }
  const body = canonical({
    apiVersion: '0.0.1',
    kind: 'dsse',
    spec: {
      envelopeHash: { algorithm: 'sha256', value: hex(sha256(Buffer.from(canonical(parsed)))) },
      payloadHash: { algorithm: 'sha256', value: hex(sha256(der(parsed.payload))) },
      signatures: [{ signature: parsed.signatures[0]?.sig, verifier: verifiers[0] }],
    },
  })
  const head = {
    body: Buffer.from(body).toString('base64'),
    integratedTime: Math.floor(fixedClock().getTime() / 1000),
    logID: hex(sha256(rekorSpki)),
    logIndex: 7_000_001,
  }
  const earlier = sha256(Buffer.from([0]), Buffer.from('an earlier entry'))
  const rootHash = sha256(Buffer.from([1]), earlier, sha256(Buffer.from([0]), Buffer.from(body)))
  const note = `rekor.fake.test - 2605736670972794746\n2\n${rootHash.toString('base64')}\n`
  const noteSig = Buffer.concat([sha256(rekorSpki).subarray(0, 4), signed(note)]).toString('base64')
  const checkpoint = `${note}\n${String.fromCodePoint(0x2014)} rekor.fake.test ${noteSig}\n`
  const proof = {
    checkpoint,
    hashes: [hex(earlier)],
    logIndex: 1,
    rootHash: hex(rootHash),
    treeSize: 2,
  }
  const set = signed(canonical(head)).toString('base64')
  const more = dropProof ? {} : { inclusionProof: proof }
  return { ...head, verification: { signedEntryTimestamp: set, ...more } }
}

/** The fake services behind one fetch: the GitHub token endpoint, Fulcio and Rekor, with per-call behaviour. */
function fakeSigstore(options: FakeOptions) {
  const calls: string[] = []
  const entries = new Map<string, unknown>()
  const rekor = (body: string, behaviour: Behaviour | undefined): Response => {
    const proposed = (JSON.parse(body) as { spec: { proposedContent: Proposed } }).spec
    const entry = entryOf(proposed.proposedContent, options.dropProof === true)
    const uuid = hex(sha256(Buffer.from(entry.body)))
    const location = `/api/v1/log/entries/${uuid}`
    if (entries.has(uuid)) return answer(409, { message: 'already exists' }, location)
    entries.set(uuid, entry)
    if (behaviour === 'timeout-logged') throw timeout()
    return answer(201, { [uuid]: entry }, location)
  }
  const served = (url: URL, init: RequestInit | undefined, behaviour?: Behaviour): Response => {
    if (url.host === 'fulcio.fake.test') {
      const certificates = [pemOf(recorded.leaves[options.leaf]), pemOf(recorded.ca)]
      return answer(200, { signedCertificateEmbeddedSct: { chain: { certificates } } })
    }
    if (init?.method === 'POST') return rekor(init.body as string, behaviour)
    const uuid = url.pathname.split('/').at(-1) ?? ''
    return answer(200, { [uuid]: entries.get(uuid) })
  }
  const fetcher = (input: string | URL | Request, init?: RequestInit): Promise<Response> => {
    const url = new URL(input as string)
    calls.push(`${init?.method ?? 'GET'} ${url.host}${url.pathname}`)
    if (url.host === 'token.actions.fake.test')
      return Promise.resolve(answer(200, { value: token }))
    const behaviour = (url.host === 'fulcio.fake.test' ? options.fulcio : options.rekor)?.shift()
    if (behaviour === 'timeout') return Promise.reject(timeout())
    if (behaviour === 'refused') return Promise.reject(new TypeError('fetch failed'))
    if (typeof behaviour === 'number') return Promise.resolve(answer(behaviour, {}))
    return Promise.resolve().then(() => served(url, init, behaviour))
  }
  return { calls, fetch: fetcher }
}

const jwt = (claims: object): string =>
  ['{}', JSON.stringify(claims), 'sig']
    .map((one) => Buffer.from(one).toString('base64url'))
    .join('.')
const token = jwt({ sub: 'repo:acme/refund-helper', aud: 'sigstore' })
const githubEnv: Record<string, string> = {
  GITHUB_ACTIONS: 'true',
  ACTIONS_ID_TOKEN_REQUEST_URL: 'https://token.actions.fake.test/token?api-version=2.0',
  ACTIONS_ID_TOKEN_REQUEST_TOKEN: 'request-token',
}
const gitlabEnv = { GITLAB_CI: 'true', SIGSTORE_ID_TOKEN: jwt({ sub: 'p', aud: ['sigstore'] }) }
const workflow = 'acme/refund-helper/.github/workflows/release.yml@refs/heads/main'
const pipeline = 'gitlab.com/acme/refund-helper//.gitlab-ci.yml@refs/heads/main'
const github = {
  issuer: 'https://token.actions.githubusercontent.com',
  subjectUri: `https://github.com/${workflow}`,
  claims: { '1.3.6.1.4.1.57264.1.15': '495574555', '1.3.6.1.4.1.57264.1.17': '71096353' },
}

/** Pins the GitHub workflow and the GitLab pipeline in the scratch project's trust policy. */
function pinCi(scratch: Scratch): void {
  const file = join(scratch.root, '.baori/trust/trust-policy.json')
  const policy = JSON.parse(readFileSync(file, 'utf8')) as Record<string, unknown>
  const at = { signing: 'keyless', scope: ['test'], label: 'ci', added_at: '2026-11-01T00:00:00Z' }
  const ids = (repository_id: string, repository_owner_id: string, job_workflow_ref: string) => ({
    repository_id,
    repository_owner_id,
    job_workflow_ref,
  })
  const gitlab = { project_id: '4242', namespace_id: '77', ci_config_ref_uri: pipeline }
  const ci_identities = [
    {
      ...at,
      provider: 'github',
      issuer: github.issuer,
      claims: ids('495574555', '71096353', workflow),
    },
    { ...at, provider: 'gitlab', issuer: 'https://gitlab.com', claims: gitlab },
  ]
  writeFileSync(file, JSON.stringify({ ...policy, ci_identities }))
}

const root = () => {
  const loaded = loadTrustedRoot(der(recorded.root))
  assert.ok(loaded.ok)
  return loaded.root
}

/** Runs baori release --ci over a shop project with the fake Sigstore; gives the exit code, the line and the project. */
async function ciRelease(options: FakeOptions, env: Record<string, string> = githubEnv) {
  const scratch = shopProject(testKey('ec'))
  pinCi(scratch)
  const fake = fakeSigstore(options)
  const io = keep(scratch.root)
  const net = { fetch: fake.fetch, now: () => 0, sleep: () => Promise.resolve() }
  const flags = { target: 'source', sign: 'test', environment: 'staging', ci: true } as const
  const code = await releaseCommand(flags, io, {
    ...commandSeams(scratch),
    env: (name) => env[name],
    fetch: fake.fetch,
    keyless: { net, key: pkcs8(recorded.fakeSignerPkcs8), shippedRoot: root },
  })
  assert.equal(io.lines.length, 1)
  const line = JSON.parse(io.lines[0] ?? '') as Record<string, unknown>
  return { code, line, scratch, calls: fake.calls }
}

const releaseType = 'application/vnd.baori.release.v1+json' as PayloadType
const shipped = (scratch: Scratch, file: string): Buffer =>
  readFileSync(join(scratch.root, '.baori/ship/1', file))
const releaseOf = (scratch: Scratch) =>
  JSON.parse(shipped(scratch, 'release.json').toString('utf8')) as {
    source: { repository: string; ci: unknown }
    builder: { kind: string }
  }

// @obligation AC-30
// @obligation AC-42
void test('EF-19 AC-30 AC-42: GitHub keyless signs, the bundle passes verifyKeyless and source.ci is the certificate, not the env', async () => {
  const fakeEnv = { ...githubEnv, GITHUB_REPOSITORY: 'evil/other', GITHUB_RUN_ID: '1' }
  const { code, line, scratch, calls } = await ciRelease({ leaf: 'github' }, fakeEnv)
  try {
    assert.equal(code, 0)
    const { digest } = line
    const identity = github.subjectUri
    const ok = { ok: true, environment: 'staging', release: 1, digest, written: true }
    assert.deepEqual(line, { ...ok, signer: 'keyless', identity })
    const release = releaseOf(scratch)
    const run_url = 'https://github.com/acme/refund-helper/actions/runs/123456789'
    const ci = { provider: 'github', pipeline: 'release.yml', run: '123456789', run_url }
    assert.deepEqual(release.source.ci, ci)
    assert.equal(release.source.repository, 'https://github.com/acme/refund-helper')
    assert.equal(release.builder.kind, 'ci')
    const keyless = { identity: github, trustedRoot: der(recorded.root) }
    const options = { payloadType: releaseType, keyless, now: fixedClock() }
    const verified = await verifyKeyless(shipped(scratch, 'release.sigstore.json'), options)
    assert.ok(verified.ok)
    const first = ['GET token.actions.fake.test/token', 'POST fulcio.fake.test/api/v2/signingCert']
    assert.deepEqual(calls.slice(0, 2), first)
  } finally {
    scratch.drop()
  }
})

// @obligation AC-30
void test('EF-19 AC-30: GitLab keyless signs from SIGSTORE_ID_TOKEN with source.ci from the certificate', async () => {
  const { code, line, scratch } = await ciRelease({ leaf: 'gitlab' }, gitlabEnv)
  try {
    assert.equal(code, 0)
    assert.equal(line.identity, `https://${pipeline}`)
    const run_url = 'https://gitlab.com/acme/refund-helper/-/jobs/987654'
    const ci = { provider: 'gitlab', pipeline: '.gitlab-ci.yml', run: '987654', run_url }
    assert.deepEqual(releaseOf(scratch).source.ci, ci)
  } finally {
    scratch.drop()
  }
})

const refusals: [FakeOptions, string][] = [
  [{ leaf: 'wrongIssuer' }, 'identity-mismatch'],
  [{ leaf: 'wrongRepo' }, 'identity-name-only'],
  [{ leaf: 'expired' }, 'wrong-key'],
  [{ leaf: 'github', dropProof: true }, 'no inclusion proof'],
  [{ leaf: 'otherCommit' }, 'names commit 0{40}'],
  [{ leaf: 'github', fulcio: [200] }, 'no certificate with an embedded SCT'],
]

// @obligation AC-31
void test('EF-19 AC-31: a wrong issuer, wrong repository, expired certificate or missing proof is refused and no bundle is kept', async () => {
  for (const [options, says] of refusals) {
    const { code, line, scratch } = await ciRelease(options)
    try {
      assert.equal(code, 1, says)
      assert.equal(line.code, 'release-sign-failed')
      assert.match(String(line.message), new RegExp(says, 'u'))
      assert.equal(existsSync(join(scratch.root, '.baori/ship/1')), false)
    } finally {
      scratch.drop()
    }
  }
})

// @obligation AC-33
void test('EF-19 AC-33: a Rekor upload that times out and answers 409 on retry fetches the existing entry, no fallback', async () => {
  const { code, line, scratch, calls } = await ciRelease({
    leaf: 'github',
    rekor: ['timeout-logged'],
  })
  try {
    assert.equal(code, 0)
    assert.equal(line.signer, 'keyless')
    assert.equal(line.fallback, undefined)
    const posts = calls.filter((one) => one === 'POST rekor.fake.test/api/v1/log/entries')
    assert.equal(posts.length, 2)
    assert.match(
      String(calls.at(-1)),
      /^GET rekor\.fake\.test\/api\/v1\/log\/entries\/[0-9a-f]{64}$/u,
    )
  } finally {
    scratch.drop()
  }
})
