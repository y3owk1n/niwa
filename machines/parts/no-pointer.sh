# For compositors that draw the pointer into the screen, over the text that a check reads.
# The theme "niwa" has one pointer, a transparent pixel.
mkdir -p /usr/share/icons/niwa/cursors
printf '[Icon Theme]\nName=niwa\n' > /usr/share/icons/niwa/index.theme
python3 - <<'X'
import struct
head = b"Xcur" + struct.pack("<3I", 16, 0x10000, 1)
size, at = 24, 28
entry = struct.pack("<3I", 0xFFFD0002, size, at)
image = struct.pack("<9I", 36, 0xFFFD0002, size, 1, 1, 1, 0, 0, 0)
open("/usr/share/icons/niwa/cursors/default", "wb").write(head + entry + image + bytes(4))
X
