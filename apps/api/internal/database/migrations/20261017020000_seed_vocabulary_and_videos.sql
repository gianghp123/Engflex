-- +goose Up
-- Seed sample vocabulary content for the admin console's vocabulary tab,
-- which otherwise starts completely empty. A few rows are left as draft on
-- purpose so the publish/unpublish action has something to do. Video seeds
-- live in the seed bundle (apps/api/scripts/seed_from_bundle.py).

-- Vocabulary categories -------------------------------------------------------
INSERT INTO vocabulary_categories (id, name, description) VALUES
 ('55555555-0000-4000-8000-000000000001','Backend & Database','Server-side and data-storage terms.'),
 ('55555555-0000-4000-8000-000000000002','Frontend & UI','Client-side and interface terms.'),
 ('55555555-0000-4000-8000-000000000003','DevOps & Cloud','Deployment, infra and operations terms.'),
 ('55555555-0000-4000-8000-000000000004','AI & Machine Learning','Model training and inference terms.'),
 ('55555555-0000-4000-8000-000000000005','Distributed Systems','Multi-node and consistency terms.')
ON CONFLICT (id) DO NOTHING;

-- Dictionary entries (shared vocabulary_items, admin-curated) ----------------
INSERT INTO vocabulary_items (id, term, definition, cefr, part_of_speech, status) VALUES
 ('66666666-0000-4000-8000-000000000001','idempotent','An operation that can be applied multiple times without changing the result beyond the first application.','C1','adjective','published'),
 ('66666666-0000-4000-8000-000000000002','connection pooling','Reusing a set of open database connections instead of opening a new one per request.','B1','noun','published'),
 ('66666666-0000-4000-8000-000000000003','cache invalidation','Removing or marking stale a cached value so the next read fetches fresh data.','B2','noun','published'),
 ('66666666-0000-4000-8000-000000000004','sharding','Splitting a dataset across multiple databases or nodes to spread load.','C1','noun','published'),
 ('66666666-0000-4000-8000-000000000005','eventual consistency','A guarantee that replicas converge to the same value given no new writes, but not immediately.','C1','noun','draft'),
 ('66666666-0000-4000-8000-000000000006','container orchestration','Automated deployment, scaling and management of containerized applications.','B2','noun','published'),
 ('66666666-0000-4000-8000-000000000007','blue-green deployment','A release strategy that runs two production environments and switches traffic between them.','B2','noun','draft'),
 ('66666666-0000-4000-8000-000000000008','load balancer','A component that distributes incoming requests across multiple servers.','A2','noun','published'),
 ('66666666-0000-4000-8000-000000000009','responsive design','Layout that adapts to different screen sizes.','B1','noun','published'),
 ('66666666-0000-4000-8000-00000000000a','hydration','Attaching client-side interactivity to server-rendered HTML.','B2','noun','published'),
 ('66666666-0000-4000-8000-00000000000b','gradient descent','An optimization algorithm that iteratively moves parameters toward lower loss.','C1','noun','published'),
 ('66666666-0000-4000-8000-00000000000c','overfitting','A model that fits training data too closely and generalizes poorly.','B2','noun','draft')
ON CONFLICT (id) DO NOTHING;

-- System flashcard decks -------------------------------------------------------
INSERT INTO vocabulary_decks (id, user_id, category_id, name, description, thumbnail_url, level, is_default, status) VALUES
 ('77777777-0000-4000-8000-000000000001','system','55555555-0000-4000-8000-000000000001','Backend Essentials','Core server-side vocabulary for daily standups and code review.','','B1',true,'published'),
 ('77777777-0000-4000-8000-000000000002','system','55555555-0000-4000-8000-000000000003','Cloud & DevOps Starter','Deployment and infra terms for onboarding engineers.','','B2',true,'published'),
 ('77777777-0000-4000-8000-000000000003','system','55555555-0000-4000-8000-000000000004','AI/ML Fundamentals','Vocabulary for reading ML papers and design docs.','','C1',true,'draft')
ON CONFLICT (id) DO NOTHING;

-- Cards inside the system decks ------------------------------------------------
INSERT INTO vocabulary_deck_items (id, deck_id, phrase, normalized_phrase, meaning, example_sentence, note) VALUES
 ('88888888-0000-4000-8000-000000000001','77777777-0000-4000-8000-000000000001','idempotent','idempotent','can be applied repeatedly with the same result','Retrying an idempotent request is always safe.',''),
 ('88888888-0000-4000-8000-000000000002','77777777-0000-4000-8000-000000000001','connection pooling','connection pooling','reusing open DB connections instead of opening new ones','We enabled connection pooling to cut latency under load.',''),
 ('88888888-0000-4000-8000-000000000003','77777777-0000-4000-8000-000000000002','load balancer','load balancer','distributes traffic across servers','The load balancer took the unhealthy instance out of rotation.',''),
 ('88888888-0000-4000-8000-000000000004','77777777-0000-4000-8000-000000000002','blue-green deployment','blue-green deployment','release strategy swapping two live environments','We rolled back instantly thanks to the blue-green deployment.',''),
 ('88888888-0000-4000-8000-000000000005','77777777-0000-4000-8000-000000000003','gradient descent','gradient descent','optimization algorithm minimizing loss step by step','Gradient descent converged after 200 epochs.','')
ON CONFLICT (id) DO NOTHING;

-- +goose Down
DELETE FROM vocabulary_deck_items WHERE id IN (
  '88888888-0000-4000-8000-000000000001','88888888-0000-4000-8000-000000000002',
  '88888888-0000-4000-8000-000000000003','88888888-0000-4000-8000-000000000004',
  '88888888-0000-4000-8000-000000000005');
DELETE FROM vocabulary_decks WHERE id IN (
  '77777777-0000-4000-8000-000000000001','77777777-0000-4000-8000-000000000002',
  '77777777-0000-4000-8000-000000000003');
DELETE FROM vocabulary_items WHERE id IN (
  '66666666-0000-4000-8000-000000000001','66666666-0000-4000-8000-000000000002',
  '66666666-0000-4000-8000-000000000003','66666666-0000-4000-8000-000000000004',
  '66666666-0000-4000-8000-000000000005','66666666-0000-4000-8000-000000000006',
  '66666666-0000-4000-8000-000000000007','66666666-0000-4000-8000-000000000008',
  '66666666-0000-4000-8000-000000000009','66666666-0000-4000-8000-00000000000a',
  '66666666-0000-4000-8000-00000000000b','66666666-0000-4000-8000-00000000000c');
DELETE FROM vocabulary_categories WHERE id IN (
  '55555555-0000-4000-8000-000000000001','55555555-0000-4000-8000-000000000002',
  '55555555-0000-4000-8000-000000000003','55555555-0000-4000-8000-000000000004',
  '55555555-0000-4000-8000-000000000005');
