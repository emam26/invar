POST {{base_url}}/reset
HTTP 204

POST {{base_url}}/webhook
Content-Type: application/json
file,fixtures/placed.json;
HTTP 200

POST {{base_url}}/webhook
Content-Type: application/json
file,fixtures/paid.json;
HTTP 200

POST {{base_url}}/webhook
Content-Type: application/json
file,fixtures/shipped.json;
HTTP 200

POST {{base_url}}/webhook
Content-Type: application/json
[Options]
repeat: 2
file,fixtures/delivered.json;
HTTP 200

GET {{base_url}}/state
HTTP 200
[Asserts]
jsonpath "$.order.revision" == {{expected_revision}}
jsonpath "$.order.payments" == 1
