-- skybox presets for the 3d view, managed by admins, picked by the schematic owners
create table skybox(
    uid uuid primary key not null default gen_random_uuid(),
    name varchar(128) not null unique,
    description varchar not null default '',
    -- "#rrggbb", fog color
    base_color varchar(7) not null default '#8cbafa',
    -- 6 texture strings in player:set_sky order: Y+, Y-, X+, X-, Z-, Z+
    textures jsonb not null,
    created bigint not null default 0
);

-- convert the custom skyboxes of the schematics to presets, one per distinct textures/fog color
insert into skybox(name, textures, base_color, created)
select distinct on (s.view_sky->'textures', coalesce(s.view_sky->>'base_color', '#8cbafa'))
    left(s.name || ' (' || u.name || ')', 128),
    s.view_sky->'textures',
    coalesce(s.view_sky->>'base_color', '#8cbafa'),
    (extract(epoch from now()) * 1000)::bigint
from schema s
join public.user u on u.uid = s.user_uid
where s.view_sky->>'type' = 'skybox'
order by s.view_sky->'textures', coalesce(s.view_sky->>'base_color', '#8cbafa'), s.created;

-- reference the presets
update schema set view_sky = jsonb_build_object('type', 'skybox', 'skybox_uid', k.uid::text)
from skybox k
where schema.view_sky->>'type' = 'skybox'
and schema.view_sky->'textures' = k.textures
and coalesce(schema.view_sky->>'base_color', '#8cbafa') = k.base_color;
