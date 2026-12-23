# Availability

An example to replace. It is implemented by `tests/browser/availability.spec.ts`
and `tests/api/availability.spec.ts`.

## Preconditions

- The Target Environment is deployed.

## Cases

### The web application opens (positive)

1. Open the web address.
2. The page loads without an error.

### The API answers (positive)

1. Send a request to the API address.
2. The answer is not a server error.
