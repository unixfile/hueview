-- c
CREATE TABLE a (
  id INT NOT NULL,
  s VARCHAR(10) DEFAULT 'one'
);
INSERT INTO a VALUES (1, 'two');
SELECT COUNT(*), `s` FROM a WHERE s = "three";
/* d */
UPDATE a SET id = 2;
