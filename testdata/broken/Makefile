# c
CC := gcc
X = "one"
SRC = $(wildcard *.c)

all: a b
	@echo "two" $(CC)
	$(CC) -o $@ ${SRC}

ifeq ($(X),1)
Y = 'three'
endif

.PHONY: all
clean:
	rm -f a
