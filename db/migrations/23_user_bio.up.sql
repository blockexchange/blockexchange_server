-- free text (markdown) shown on the public user profile
alter table "user" add column bio varchar(8000) not null default '';
