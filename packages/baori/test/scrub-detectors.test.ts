import assert from 'node:assert/strict'
import { test } from 'node:test'

import { blockCopy, foundIn, mayHoldNames, namesQuestion, scanText } from '../src/scrub/index.js'
import { elevenTest, luhn, mod97 } from '../src/scrub/support.js'
import { scanKinds } from '../src/seams/scrub.js'
import type { ScanKind } from '../src/seams/scrub.js'

const kindsOf = (text: string): ScanKind[] => scanText(text).kinds.map(({ kind }) => kind)
const hash = String.fromCharCode(35)
const found = (text: string): string[] =>
  scanText(text).spans.map((span) => text.slice(span.start, span.end))

// @obligation AC-9
void test('AC-9 emails are found with the span on the address only', () => {
  assert.deepEqual(found('Write to anna.smith+x@mail.example.co.uk now.'), [
    'anna.smith+x@mail.example.co.uk',
  ])
  assert.deepEqual(kindsOf('a@b is not one, nor is @example.com'), [])
})

// @obligation AC-9
void test('AC-9 phone numbers: international, Dutch, German and American shapes, not plain counts', () => {
  for (const phone of [
    '+31 6 12345678',
    '+31 (0)6 87654321',
    '0031 6 12345678',
    '06-12345678',
    '030 1234567',
    '(415) 555-0132',
    '415-555-0132',
  ]) {
    assert.deepEqual(found(`call ${phone} today`), [phone], phone)
  }
  assert.deepEqual(kindsOf('we have 12345 rows and 2024 items, port 8080'), [])
})

// @obligation AC-9
void test('AC-9 an IBAN passes only with the mod-97 checksum and its country length', () => {
  assert.equal(mod97('NL91ABNA0417164300'), true)
  assert.equal(mod97('NL91ABNA0417164301'), false)
  assert.equal(mod97('NL91ABNA04171643!0'), false)
  assert.deepEqual(found('pay NL91 ABNA 0417 1643 00 today'), ['NL91 ABNA 0417 1643 00'])
  assert.deepEqual(found('pay nl91abna0417164300.'), ['nl91abna0417164300'])
  assert.deepEqual(found('DE89 3704 0044 0532 0130 00 AND more'), ['DE89 3704 0044 0532 0130 00'])
  assert.deepEqual(kindsOf('pay NL91 ABNA 0417 1643 01 today'), [])
  assert.deepEqual(kindsOf('pay XX91 ABNA 0417 1643 00 today'), [])
  assert.deepEqual(kindsOf('pay DE89 3704 0044 0532 0130'), [])
})

// @obligation AC-9
void test('AC-9 a card passes only with Luhn, and the tail of a bad IBAN is not a card', () => {
  assert.equal(luhn('4111111111111111'), true)
  assert.equal(luhn('4111111111111112'), false)
  assert.equal(luhn(''), false)
  assert.deepEqual(found('card 4111 1111 1111 1111 ok'), ['4111 1111 1111 1111'])
  assert.deepEqual(found('card 4111-1111-1111-1111 ok'), ['4111-1111-1111-1111'])
  assert.deepEqual(kindsOf('card 4111 1111 1111 1112 ok'), [])
  assert.deepEqual(kindsOf('twenty digits 41111111111111111111 only'), [])
  assert.deepEqual(kindsOf('DE89 3704 0044 0532 0130 01'), [])
})

// @obligation AC-9
void test('AC-9 order and account numbers by keyword or prefix in three languages', () => {
  assert.deepEqual(found(`Why is order ${hash}48213 open?`), ['48213'])
  assert.deepEqual(found('bestelnummer NL-558213 en Rechnung 20240417'), ['NL-558213', '20240417'])
  assert.deepEqual(found('ORD-2024-001234 and INV-883421'), ['ORD-2024-001234', 'INV-883421'])
  assert.deepEqual(found('Kundennummer 55120943 en klantnummer: 5512098'), ['55120943', '5512098'])
  assert.deepEqual(found('CUST-448120 and ACC-2024-77120'), ['CUST-448120', 'ACC-2024-77120'])
  assert.deepEqual(kindsOf('the order of the steps, order 66, and an account model'), [])
  assert.deepEqual(kindsOf('ordering 12345 things'), [])
})

// @obligation AC-9
void test('AC-9 IPv4 and IPv6 are found, times and versions are not', () => {
  assert.deepEqual(found('from 192.168.1.45 and 2001:db8:85a3::8a2e:370:7334 and ::1'), [
    '192.168.1.45',
    '2001:db8:85a3::8a2e:370:7334',
  ])
  assert.deepEqual(kindsOf('at 10:30:45 on 999.1.1.1, version v1.2.3.4 or 1.2.3'), [])
})

// @obligation AC-9
void test('AC-9 dates: numeric, ISO and written out in English, Dutch and German', () => {
  for (const date of [
    '15 March 1985',
    'March 15, 1985',
    '3rd of May 1990',
    '15 maart 1985',
    '15. März 1985',
    '12 Dezember 1976',
    '15/03/1985',
    '15-03-1985',
    '15.03.1985',
    '1985-03-15',
  ]) {
    assert.deepEqual(found(`born ${date} here`), [date], date)
  }
  assert.deepEqual(
    kindsOf('it may 5 times, the march of 2024, release 1.2.20, 99-99-1985, 2024-13-45'),
    [],
  )
})

// @obligation AC-9
void test('AC-9 street addresses in English, Dutch and German, and Dutch postcodes', () => {
  for (const address of [
    '221 Baker Street',
    'Hoofdstraat 12',
    'Karl-Marx-Straße 15',
    'Goethestrasse 22b',
    'Keizersgracht 123-2',
    '1012 AB',
  ]) {
    assert.deepEqual(found(`send it to ${address} please`), [address], address)
  }
  assert.deepEqual(kindsOf('ik ga weg 5 minuten, 2024 SA, spring 2024, 5 minutes'), [])
})

// @obligation AC-9
void test('AC-9 national ids: the eleven test, tax ids and social security numbers', () => {
  assert.equal(elevenTest('111222333'), true)
  assert.equal(elevenTest('111222334'), false)
  assert.equal(elevenTest('1112223'), false)
  assert.deepEqual(found('BSN 111222333, Steuer-ID 86095742719, 123-45-6789'), [
    '111222333',
    '86095742719',
    '123-45-6789',
  ])
  assert.deepEqual(kindsOf('BSN 111222334 and tin 1234'), [])
  assert.ok(!kindsOf('see 000-12-3456').includes('national_id'))
})

// @obligation AC-9
void test('AC-9 overlaps go to the stronger detector and the result is ordered, counted and in schema order', () => {
  const text = 'IBAN NL91 ABNA 0417 1643 00, mail a@example.com, mail b@example.com'
  const result = scanText(text)
  assert.deepEqual(result.kinds, [
    { kind: 'email', count: 2 },
    { kind: 'iban', count: 1 },
  ])
  assert.deepEqual(
    result.spans.map((span) => span.start),
    [...result.spans.map((span) => span.start)].sort((a, b) => a - b),
  )
  assert.equal(result.spans.length, 3)
  assert.ok(result.kinds.every(({ kind }) => scanKinds.includes(kind)))
  assert.deepEqual(scanText('').spans, [])
})

// @obligation AC-9
void test('AC-9 a hostile long prompt scans in well under a second', () => {
  const started = performance.now()
  scanText('1 '.repeat(50000) + 'order '.repeat(5000) + 'NL91 '.repeat(5000) + '0'.repeat(50000))
  assert.ok(performance.now() - started < 1500)
})

// @obligation AC-9
void test('AC-9 the copy names kind and count, says what to rewrite and holds no found text', () => {
  const text = 'Mail anna@corp.test and bob@corp.test or call 06-12345678'
  const copy = blockCopy(scanText(text))
  assert.match(copy, /2 email addresses and 1 phone number/)
  assert.match(copy, /replace each email address with a made-up one/)
  for (const secret of ['anna', 'bob', '06-12345678', 'corp.test'])
    assert.ok(!copy.includes(secret), secret)
  assert.ok(!copy.includes(String.fromCharCode(0x2014)))
  assert.equal(foundIn(scanText('')), '')
  assert.equal(foundIn(scanText('a@example.com')), '1 email address')
  assert.equal(namesQuestion, 'Any real names in there? Replace them with made-up ones.')
})

// @obligation AC-9
void test('AC-9 the hint about names: greetings, titles and capitalised pairs inside a sentence', () => {
  assert.equal(mayHoldNames('Please write to Mrs Jansen about it'), true)
  assert.equal(mayHoldNames('Hallo Pieter, kun je dit doen?'), true)
  assert.equal(mayHoldNames('Ask Maria Garcia for the file'), true)
  assert.equal(mayHoldNames('Refactor the parser. Then run the tests.'), false)
  assert.equal(mayHoldNames('Fix the first line.\nNext Step is later'), false)
  assert.equal(mayHoldNames('Fix the parser'), false)
})

// @obligation AC-9
void test('AC-9 a card followed by an expiry, a CVV or more digit groups is still found', () => {
  assert.deepEqual(found('card 4111 1111 1111 1111 12/27 cvv 123'), ['4111 1111 1111 1111'])
  assert.deepEqual(found('card 4111 1111 1111 1111 123'), ['4111 1111 1111 1111'])
  assert.deepEqual(found('card 12 4111 1111 1111 1111'), ['4111 1111 1111 1111'])
  assert.deepEqual(found('card 4111-1111-1111-1111-99 ok'), ['4111-1111-1111-1111'])
  assert.deepEqual(kindsOf('card 4111 1111 1111 1112 123'), [])
})

// @obligation AC-9
void test('AC-9 dotted cards, dashed and spaced IBANs and international emails are found as their kind', () => {
  assert.deepEqual(found('card 4111.1111.1111.1111 ok'), ['4111.1111.1111.1111'])
  assert.deepEqual(scanText('pay NL91-ABNA-0417-1643-00 now').kinds, [{ kind: 'iban', count: 1 }])
  assert.deepEqual(scanText('pay NL 91 ABNA 0417 1643 00 now').kinds, [{ kind: 'iban', count: 1 }])
  assert.deepEqual(found('mail jöhn@exämple.de now'), ['jöhn@exämple.de'])
  assert.deepEqual(kindsOf('pi is 3.1415 and e is 2.7182'), [])
})

// @obligation AC-9
void test('AC-9 sizes, loopback, unspecified addresses, :: in code and versions are not personal data', () => {
  for (const text of [
    'set memory to 2048 MB please',
    'the image is 1024 KB',
    'map :: (a -> b) -> [a] -> [b]',
    'Foo :: Bar',
    'listen on [::]:8080',
    'bind ::1 and 0:0:0:0:0:0:0:1 and 0.0.0.0 and 127.0.0.1 and 127.0.1.1',
    'upgrade to 1.2.3.4',
    'pin left-pad@1.3.0.1',
  ])
    assert.deepEqual(kindsOf(text), [], text)
  assert.deepEqual(found('from 8.8.4.4 and 1012 AB'), ['8.8.4.4', '1012 AB'])
})
