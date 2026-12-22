# Data mẫu để demo admin

Mỗi mục dưới đây là một JSON/form ready-to-paste. Thứ tự tạo quan trọng — tạo
"cha" trước mới có id để chọn ở form "con" (Section trước Lesson, Lesson
trước Activity, Topic + Persona trước Scenario).

## Mục lục

1. [Lessons](#1-lessons) — section → lesson → activity (4 loại)
2. [Stories](#2-stories) — truyện đọc + sentence timeline
3. [Videos](#3-videos) — exercise + transcript
4. [Exams TOEIC](#4-exams-toeic) — import folder
5. [Scenarios](#5-scenarios) — topic + persona + scenario (cho hội thoại AI)

---

## 1. Lessons

### 1.1 Section (nhóm cha của nhiều lesson)

Form fields (Admin → Lessons → tab Sections → nút Create):

| Field | Giá trị mẫu |
|---|---|
| Slug | `demo-beginner-pack` |
| Title | `Demo Beginner Pack` |
| Description | `Gói bài học khởi đầu dành cho demo trước hội đồng.` |
| CEFR band | `A1` |
| Position | `100` |

### 1.2 Lesson (thuộc Section ở trên)

Form fields (Admin → Lessons → tab Lessons → nút Create):

| Field | Giá trị mẫu |
|---|---|
| Slug | `demo-greetings` |
| Title | `Demo — Greetings & Small Talk` |
| Section | *chọn "Demo Beginner Pack" ở dropdown* |
| CEFR | `A1` |
| Skill (optional) | `reading` |
| Description | `Luyện hội thoại chào hỏi hằng ngày. Kết hợp đọc, nghe và nói.` |
| Estimated duration (min) | `15` |
| Cover image URL | (để trống hoặc paste URL ảnh bất kỳ) |

### 1.3 Activity — Reading

Config (JSON):

```json
{
  "text": "Hi, I'm Maria. I live in Hanoi and I teach English. I have two cats named Mochi and Pumpkin. Every morning I drink coffee and read the news before going to school.",
  "questions": [
    {
      "stem": "Where does Maria live?",
      "instruction": "Pick the best answer.",
      "options": [
        { "key": "a", "text": "Ho Chi Minh City" },
        { "key": "b", "text": "Hanoi" },
        { "key": "c", "text": "Da Nang" },
        { "key": "d", "text": "Hue" }
      ],
      "answerKey": "b",
      "explanation": "The passage says 'I live in Hanoi'."
    },
    {
      "stem": "What does Maria do before school?",
      "instruction": "Pick the best answer.",
      "options": [
        { "key": "a", "text": "She feeds her cats and runs." },
        { "key": "b", "text": "She drinks coffee and reads the news." },
        { "key": "c", "text": "She teaches English online." },
        { "key": "d", "text": "She prepares breakfast for her family." }
      ],
      "answerKey": "b",
      "explanation": "'Every morning I drink coffee and read the news before going to school.'"
    }
  ]
}
```

### 1.4 Activity — Listening

Phải upload audio trước (nút Upload mp3 trong form), sau khi upload xong
dán key vào `audioKey`:

```json
{
  "audioKey": "listening/<KEY-SAU-KHI-UPLOAD>.mp3",
  "script": [
    { "speaker": "Anna", "voice": "female", "text": "Hey Mark, are you going to the gym tonight?" },
    { "speaker": "Mark", "voice": "male", "text": "Yeah, around seven. Want to join me?" },
    { "speaker": "Anna", "voice": "female", "text": "Sure, see you at the entrance." }
  ],
  "questions": [
    {
      "stem": "What time is Mark going to the gym?",
      "instruction": "Listen and pick the correct time.",
      "options": [
        { "key": "a", "text": "6 PM" },
        { "key": "b", "text": "7 PM" },
        { "key": "c", "text": "8 PM" },
        { "key": "d", "text": "9 PM" }
      ],
      "answerKey": "b",
      "explanation": "Mark says 'around seven'."
    }
  ]
}
```

### 1.5 Activity — Writing

```json
{
  "task": "email",
  "instructions": "Write a short email to your English teacher to say you will be absent next Monday. Explain the reason briefly.",
  "stimulus": "Dear teacher,\n\nI hope this email finds you well. ...",
  "minWords": 60,
  "maxWords": 120,
  "modelAnswer": "Dear Ms. Brown,\n\nI hope you are well. I'm writing to let you know that I won't be able to attend class next Monday because I have a medical appointment I cannot reschedule. I will catch up with the lesson by reading the handout and doing the homework. Thank you for understanding.\n\nBest regards,\nMinh",
  "checklist": [
    "Opens with a polite greeting (Dear ...)",
    "Clearly states the reason for being absent",
    "Shows how the writer will catch up",
    "Closes politely (Best regards, ...)"
  ]
}
```

### 1.6 Activity — Speaking

```json
{
  "items": [
    { "text": "Good morning. How are you today?", "modelAudioKey": "", "modelVoice": "female" },
    { "text": "My name is Minh and I'm learning English.", "modelAudioKey": "", "modelVoice": "female" },
    { "text": "Could you please speak a bit more slowly?", "modelAudioKey": "", "modelVoice": "female" }
  ]
}
```

---

## 2. Stories

Form fields (Admin → Stories → nút Create):

| Field | Giá trị mẫu |
|---|---|
| Title | `Demo — The Lost Cat` |
| Slug | `demo-lost-cat` |
| Title (Vietnamese) | `Con mèo đi lạc` |
| CEFR | `A2` |
| Topic | `adventure` |
| Duration (s) | `35` |
| Thumbnail | (bấm nút chọn file ảnh) |
| Audio | (bấm nút chọn file mp3) |

**Sentences (JSON array)** — dán vào textarea:

```json
[
  {
    "sequence": 1,
    "englishText": "On a sunny Saturday morning, Minh noticed her cat Mochi was missing.",
    "vietnameseText": "Vào một sáng thứ Bảy đầy nắng, Minh nhận ra con mèo Mochi của cô ấy đã biến mất.",
    "startTimestamp": 0,
    "endTimestamp": 6
  },
  {
    "sequence": 2,
    "englishText": "She searched every room in the house, but the cat was nowhere to be found.",
    "vietnameseText": "Cô ấy tìm khắp các phòng trong nhà, nhưng không thấy con mèo đâu cả.",
    "startTimestamp": 6,
    "endTimestamp": 12
  },
  {
    "sequence": 3,
    "englishText": "Minh walked around the neighborhood, calling Mochi's name softly.",
    "vietnameseText": "Minh đi quanh khu phố, gọi tên Mochi thật khẽ.",
    "startTimestamp": 12,
    "endTimestamp": 18
  },
  {
    "sequence": 4,
    "englishText": "At last, she heard a faint meow from under an old wooden bench.",
    "vietnameseText": "Cuối cùng, cô ấy nghe thấy một tiếng meo yếu ớt từ dưới một chiếc ghế gỗ cũ.",
    "startTimestamp": 18,
    "endTimestamp": 25
  },
  {
    "sequence": 5,
    "englishText": "Mochi was sitting there, waiting to be taken home.",
    "vietnameseText": "Mochi đang ngồi đó, đợi được đưa về nhà.",
    "startTimestamp": 25,
    "endTimestamp": 32
  }
]
```

> **Lưu ý**: `endTimestamp` không được vượt quá `duration` (ở đây 32 ≤ 35).
> Chọn file ảnh/audio xong sẽ hiện tên file + nút "✕" để chọn lại — upload
> thật chỉ chạy khi bấm Save.

---

## 3. Videos

### 3.1 Video Category

| Field | Giá trị mẫu |
|---|---|
| Slug | `demo-daily-english` |
| Title | `Demo — Daily English` |
| Description | `Các clip ngắn luyện tiếng Anh giao tiếp hàng ngày.` |

### 3.2 Video Exercise

| Field | Giá trị mẫu |
|---|---|
| Slug | `demo-order-coffee` |
| Title | `Demo — Ordering Coffee at a Café` |
| Category | *chọn "Demo — Daily English"* |
| CEFR | `A2` |
| Description | `Nghe hội thoại gọi cà phê, điền từ còn thiếu và luyện phát âm theo.` |
| Video URL | `https://www.youtube.com/watch?v=u-_oJYGMljE` (hoặc YouTube link bất kỳ) |
| Thumbnail URL | (có thể để trống, YouTube tự lấy) |
| Duration (s) | `72` |

### 3.3 Transcript (nhập trong tab Transcripts của video đó)

Mỗi dòng là 1 record:

```
Sequence: 1
Start: 0
End: 4
English: Hi, can I have a cappuccino, please?
Phonetic: hai, kæn aɪ hæv ə ˌkæpəˈtʃiːnoʊ pliːz
Vietnamese: Xin chào, cho tôi một ly cappuccino nhé?
```

```
Sequence: 2
Start: 4
End: 8
English: Sure, what size would you like?
Phonetic: ʃʊr, wɒt saɪz wʊd ju laɪk
Vietnamese: Được chứ, anh muốn cỡ nào?
```

```
Sequence: 3
Start: 8
End: 13
English: A medium one, with extra foam, please.
Phonetic: ə ˈmiːdiəm wʌn, wɪð ˈɛkstrə foʊm, pliːz
Vietnamese: Một ly cỡ vừa, nhiều bọt sữa một chút nhé.
```

---

## 4. Exams TOEIC (import từ thư mục)

Bấm nút **Nhập từ thư mục** ở trang Exams (type TOEIC).

| Field | Giá trị mẫu |
|---|---|
| Bộ đề | *chọn `TOEIC LR Collection 1` từ dropdown (có sẵn)* |
| Slug đề thi | `toeic-lr-collection-1-test-2` (các slug 3/4/5/6 đã có) |
| Choose folder | *trỏ tới thư mục chứa `content.json` + `images/` + `audio/`* |

> Folder mẫu đã tải xuống sẵn: `/home/nguyenvanduc/Downloads/toeic-lr-collection-1-test-1/` (hoặc tải thêm từ Study4).

Nếu chọn **— Tạo bộ đề mới —** thì cần điền thêm:
- Category slug: `demo-toeic-collection`
- Category title: `Demo TOEIC Collection`

---

## 5. Scenarios (hội thoại AI)

### 5.1 Scenario Topic

| Field | Giá trị mẫu |
|---|---|
| Slug | `demo-travel` |
| Name | `Du lịch` |
| Short name | `Travel` |
| Position | `100` |

### 5.2 Persona (nhân vật AI)

| Field | Giá trị mẫu |
|---|---|
| Name | `Emma — Hotel Receptionist` |
| Role title | `Front Desk Agent` |
| Personality | `Thân thiện, chuyên nghiệp, kiên nhẫn với người mới học tiếng Anh.` |
| Style | `Câu ngắn gọn, phát âm chậm vừa phải, hay xác nhận lại thông tin.` |
| Objective | `Giúp khách làm thủ tục nhận phòng (check-in) khách sạn.` |
| Gender | `female` |
| Default CEFR | `A2` |

### 5.3 Scenario

| Field | Giá trị mẫu |
|---|---|
| Topic | *chọn "Du lịch"* |
| Persona | *chọn "Emma — Hotel Receptionist"* |
| Title | `Demo — Check in at a hotel` |
| Slug | `demo-hotel-check-in` |
| CEFR | `B1` |
| Max duration (min) | `5` |
| Role (bạn đóng vai) | `Du khách đến làm thủ tục nhận phòng.` |
| Interlocutor role | `Tiếp tân khách sạn.` |
| Context | `Bạn vừa tới một khách sạn nhỏ ở Hà Nội sau chuyến bay dài. Bạn có đặt phòng 2 đêm dưới tên của mình, loại phòng superior king.` |
| Goal format | `Xác nhận được số phòng, nhận chìa khoá, biết giờ ăn sáng.` |
| Opening label | `Welcome` |
| Opening text | `Good afternoon! Welcome to Sunrise Hotel. May I have your name and booking confirmation, please?` |
| Vocab | `check-in, booking, reservation, confirmation number, breakfast, key card, floor, luggage` |
| Objectives | `Nói đúng tên và mã đặt phòng` / `Hỏi giờ ăn sáng` / `Xác nhận số tầng + số phòng` |

---

## Gợi ý thứ tự demo (cho hội đồng xem 5-7 phút)

1. **Login admin** → vào `/admin`
2. **Lessons**: tạo Section → Lesson → thêm 1 Activity Reading → paste JSON → Save → Publish
3. **Stories**: tạo mới, chọn ảnh + audio, paste sentences JSON, Save → Open để nghe phát lại
4. **Videos**: tạo exercise bằng YouTube link → mở tab Transcripts thêm 2-3 dòng
5. **Exams**: bấm Nhập từ thư mục, chọn bộ đề "TOEIC LR Collection 1" đã có, chọn folder → test tạo trong vài giây → vào Publish
6. Chuyển qua **user flow**: logout, login lại vai học viên, mở Lessons xem bài vừa tạo, làm bài Reading, nhận chấm điểm ngay

Nếu có voice: thêm bước 7 vào `/scenarios`, chọn Scenario đã tạo, bấm record, nói chuyện 1-2 lượt với Emma.
