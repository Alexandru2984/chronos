# Reference oracle

`src/chronos_evaluator/oracle/` implements the simulation of specification sections 8 to 11 with
integers only: resource production and consumption, shortages, population and stability changes,
configurable rates, conditional rules, scheduled and conditional events, effects and forks. It has
no access to HTTP, time or random numbers.

## Verification

The oracle is not its own proof. The 28 fixtures in `fixtures/simulation/` contain expected values
derived by hand from the specification, together with the derivation. `chronos-eval
validate-fixtures` compares every fixture with the oracle. Live checks compare a target with the
expected values in the fixtures.

`reference.json` contains the reference scenario of the specification. The checkpoints of
`long-run.json` were computed with a separate recurrence rather than with the oracle:

```bash
awk 'BEGIN{p=100;f=100;e=100;m=100;t=10;s=500;for(i=1;i<=100;i++){f+=2*p-p;e+=p-p;m+=int(p/10);
p+=int(p*100/10000);s=(s+5>1000)?1000:s+5;if(i==10||i==50||i==99||i==100)print i,p,f,e,m,t,s}}'
```

With the default rates, food grows and energy stays constant, so no shortage can occur. Fixtures for
shortages therefore configure other rates.

## Ambiguities

Where the specification allows several readings, the register in `fixtures/ambiguities.v1.json`
lists them with a disposition:

- `primary` and `accepted` readings pass.
- `review` readings require a manual review.

A fixture names the ambiguities that affect it. The oracle computes all permitted variants, and a
result fails only if it matches none of them. See [Specification ambiguities](ambiguities.md).
