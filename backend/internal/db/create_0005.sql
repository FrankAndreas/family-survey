-- The schema at version 0005, as the former Alembic migrations left it: existing databases have exactly this.
CREATE TABLE alembic_version (
	version_num VARCHAR(32) NOT NULL, 
	CONSTRAINT alembic_version_pkc PRIMARY KEY (version_num)
);
CREATE TABLE "answers" (
	round_id INTEGER NOT NULL, 
	item_id INTEGER NOT NULL, 
	user_id INTEGER NOT NULL, 
	value VARCHAR(5) NOT NULL, 
	CONSTRAINT pk_answers PRIMARY KEY (round_id, item_id, user_id), 
	CONSTRAINT fk_answers_user_id_users FOREIGN KEY(user_id) REFERENCES users (id), 
	CONSTRAINT fk_answers_item_id_items FOREIGN KEY(item_id) REFERENCES items (id) ON DELETE CASCADE, 
	CONSTRAINT fk_answers_round_id_rounds FOREIGN KEY(round_id) REFERENCES rounds (id) ON DELETE CASCADE
);
CREATE TABLE items (
	id INTEGER NOT NULL, 
	survey_id VARCHAR(36) NOT NULL, 
	CONSTRAINT pk_items PRIMARY KEY (id), 
	CONSTRAINT fk_items_survey_id_surveys FOREIGN KEY(survey_id) REFERENCES surveys (id) ON DELETE CASCADE
);
CREATE TABLE pictures (
	id VARCHAR(36) NOT NULL, 
	owner_id INTEGER NOT NULL, 
	label VARCHAR(40) DEFAULT '' NOT NULL, 
	category VARCHAR(30) DEFAULT '' NOT NULL, 
	created_at DATETIME NOT NULL, 
	sha256 VARCHAR(64) NOT NULL, 
	content BLOB NOT NULL, 
	thumb BLOB NOT NULL, 
	width INTEGER NOT NULL, 
	height INTEGER NOT NULL, 
	CONSTRAINT pk_pictures PRIMARY KEY (id), 
	CONSTRAINT uq_pictures_owner_id UNIQUE (owner_id, sha256), 
	CONSTRAINT fk_pictures_owner_id_users FOREIGN KEY(owner_id) REFERENCES users (id)
);
CREATE TABLE "round_items" (
	round_id INTEGER NOT NULL, 
	item_id INTEGER NOT NULL, 
	position INTEGER NOT NULL, 
	text VARCHAR(200) NOT NULL, 
	changed_at DATETIME, 
	previous_text VARCHAR(200), 
	picture_a_id VARCHAR(36), 
	picture_b_id VARCHAR(36), 
	label_a VARCHAR(40), 
	label_b VARCHAR(40), 
	CONSTRAINT pk_round_items PRIMARY KEY (round_id, item_id), 
	CONSTRAINT fk_round_items_round_id_rounds FOREIGN KEY(round_id) REFERENCES rounds (id) ON DELETE CASCADE, 
	CONSTRAINT fk_round_items_item_id_items FOREIGN KEY(item_id) REFERENCES items (id) ON DELETE CASCADE, 
	CONSTRAINT fk_round_items_picture_a_id_pictures FOREIGN KEY(picture_a_id) REFERENCES pictures (id) ON DELETE RESTRICT, 
	CONSTRAINT fk_round_items_picture_b_id_pictures FOREIGN KEY(picture_b_id) REFERENCES pictures (id) ON DELETE RESTRICT
);
CREATE TABLE round_participants (
	round_id INTEGER NOT NULL, 
	user_id INTEGER NOT NULL, 
	CONSTRAINT pk_round_participants PRIMARY KEY (round_id, user_id), 
	CONSTRAINT fk_round_participants_round_id_rounds FOREIGN KEY(round_id) REFERENCES rounds (id) ON DELETE CASCADE, 
	CONSTRAINT fk_round_participants_user_id_users FOREIGN KEY(user_id) REFERENCES users (id)
);
CREATE TABLE round_sections (
	round_id INTEGER NOT NULL, 
	position INTEGER NOT NULL, 
	title VARCHAR(60) NOT NULL, 
	start INTEGER NOT NULL, 
	CONSTRAINT pk_round_sections PRIMARY KEY (round_id, position), 
	CONSTRAINT fk_round_sections_round_id_rounds FOREIGN KEY(round_id) REFERENCES rounds (id) ON DELETE CASCADE
);
CREATE TABLE "rounds" (
	id INTEGER NOT NULL, 
	survey_id VARCHAR(36) NOT NULL, 
	number INTEGER NOT NULL, 
	opened_at DATETIME, 
	closed_at DATETIME, 
	CONSTRAINT pk_rounds PRIMARY KEY (id), 
	CONSTRAINT uq_rounds_survey_id_number UNIQUE (survey_id, number), 
	CONSTRAINT fk_rounds_survey_id_surveys FOREIGN KEY(survey_id) REFERENCES surveys (id) ON DELETE CASCADE
);
CREATE TABLE submissions (
	round_id INTEGER NOT NULL, 
	user_id INTEGER NOT NULL, 
	submitted_at DATETIME NOT NULL, 
	CONSTRAINT pk_submissions PRIMARY KEY (round_id, user_id), 
	CONSTRAINT fk_submissions_round_id_rounds FOREIGN KEY(round_id) REFERENCES rounds (id) ON DELETE CASCADE, 
	CONSTRAINT fk_submissions_user_id_users FOREIGN KEY(user_id) REFERENCES users (id)
);
CREATE TABLE surveys (
	id VARCHAR(36) NOT NULL, 
	author_id INTEGER NOT NULL, 
	title VARCHAR(120) NOT NULL, 
	created_at DATETIME NOT NULL, kind VARCHAR(8) DEFAULT 'yes_no' NOT NULL, question VARCHAR(120), 
	CONSTRAINT pk_surveys PRIMARY KEY (id), 
	CONSTRAINT fk_surveys_author_id_users FOREIGN KEY(author_id) REFERENCES users (id)
);
CREATE TABLE users (
	id INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT, 
	hub_id INTEGER NOT NULL, 
	name VARCHAR(50) NOT NULL, 
	name_key VARCHAR(50) NOT NULL, 
	role VARCHAR(6) NOT NULL, 
	language VARCHAR(2), 
	theme VARCHAR(20), 
	color VARCHAR(7), 
	is_active BOOLEAN DEFAULT 1 NOT NULL, 
	created_at DATETIME NOT NULL, 
	CONSTRAINT uq_users_hub_id UNIQUE (hub_id), 
	CONSTRAINT uq_users_name_key UNIQUE (name_key)
);
CREATE INDEX ix_items_survey_id ON items (survey_id);
CREATE UNIQUE INDEX ix_one_open_round ON rounds (survey_id) WHERE closed_at IS NULL;
CREATE INDEX ix_round_items_picture_a_id ON round_items (picture_a_id);
CREATE INDEX ix_round_items_picture_b_id ON round_items (picture_b_id);
CREATE INDEX ix_surveys_author_id ON surveys (author_id);
