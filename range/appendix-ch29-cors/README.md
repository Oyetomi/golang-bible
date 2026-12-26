# Chapter 29 CORS Practice Range (Loopback Only)

A practice target for exploiting and fixing the headline CORS misconfigurations:
1. **Dynamic Origin Reflection with Credentials**: Server reflects arbitrary client `Origin` headers alongside `Access-Control-Allow-Credentials: true`, permitting cross-origin data theft of authenticated endpoints.
2. **Subdomain / Regex Bypasses**: Bypassing naive string-matching filters (`*.meridian.bank`) using attacker subdomains.
3. **Exact Allowlist Hardening**: Restricting CORS to an immutable allowlist and attaching `Vary: Origin` to prevent CDN cache poisoning.

---

## 1. Start the Target

```sh
go run ./cmd/range
# Running on http://127.0.0.1:8629 (catalog at http://127.0.0.1:8629/labs)
```

---

## 2. Attack the Lab

### Cross-Origin Data Exfiltration
Send an authenticated request originating from `https://attacker.evil`:

```sh
curl -i -X GET http://127.0.0.1:8629/v0/api/account \
     -H "Origin: https://attacker.evil" \
     -H "Cookie: session_token=sess_victim_99182"
```

Notice the server responds with:
- `Access-Control-Allow-Origin: https://attacker.evil`
- `Access-Control-Allow-Credentials: true`

This instruction permits browser scripts on `https://attacker.evil` to read Alice's response, exfiltrating her account balance and API key (`FLAG{cors_credentialed_data_theft_8491}`).

Verify your flag:
```sh
curl -G http://127.0.0.1:8629/verify --data-urlencode "flag=FLAG{cors_credentialed_data_theft_8491}"
```

Then test the guarded route (`/v1/api/account`): untrusted origins are refused with `403 Forbidden` and zero CORS permission headers.

---

## 3. Run Automated Tests

```sh
go test -v .
# Or run the complete automated exploit PoC:
./run.sh
```
