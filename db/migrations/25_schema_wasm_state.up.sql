-- player state of the luanti wasm client ("Edit Online"): position and inventory, per schematic and user
create table schema_wasm_state(
    schema_uid uuid not null references schema(uid) on delete cascade,
    user_uid uuid not null references public.user(uid) on delete cascade,
    state jsonb not null,
    updated bigint not null,
    primary key(schema_uid, user_uid)
);
