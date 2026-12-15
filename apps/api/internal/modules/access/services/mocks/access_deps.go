// Package mocks holds hand-maintained testify mocks for the access
// module-local interfaces (PolicyDecider, UsageMeter). The AGENTS.md
// exception covers module-local interfaces: these mirror the shape mockery
// emits (EXPECT + typed Call wrappers) but are owned here, because Task 11
// (voice) and Task 12 (AI review) consume the same two shapes and there
// must be one definition, one mocks dir.
package mocks

import (
	"context"
	"time"

	"gorm.io/gorm"

	"engflex-api/internal/common/enums"
	accessservices "engflex-api/internal/modules/access/services"

	mock "github.com/stretchr/testify/mock"
)

// NewMockPolicyDecider creates a new instance of MockPolicyDecider. It also registers a testing interface on the mock and a cleanup function to assert the mocks expectations.
// The first argument is typically a *testing.T value.
func NewMockPolicyDecider(t interface {
	mock.TestingT
	Cleanup(func())
}) *MockPolicyDecider {
	if helper, ok := t.(interface{ Helper() }); ok {
		helper.Helper()
	}

	mock := &MockPolicyDecider{}
	mock.Mock.Test(t)

	t.Cleanup(func() {
		if helper, ok := t.(interface{ Helper() }); ok {
			helper.Helper()
		}
		mock.AssertExpectations(t)
	})

	return mock
}

// MockPolicyDecider is a hand-maintained mock type for the PolicyDecider type
type MockPolicyDecider struct {
	mock.Mock
}

type MockPolicyDecider_Expecter struct {
	mock *mock.Mock
}

func (_m *MockPolicyDecider) EXPECT() *MockPolicyDecider_Expecter {
	return &MockPolicyDecider_Expecter{mock: &_m.Mock}
}

// Decide provides a mock function for the type MockPolicyDecider
func (_mock *MockPolicyDecider) Decide(ctx context.Context, userID string, isAdmin bool, action accessservices.Action) (accessservices.Decision, error) {
	ret := _mock.Called(ctx, userID, isAdmin, action)

	if len(ret) == 0 {
		panic("no return value specified for Decide")
	}

	var r0 accessservices.Decision
	var r1 error
	if returnFunc, ok := ret.Get(0).(func(context.Context, string, bool, accessservices.Action) (accessservices.Decision, error)); ok {
		return returnFunc(ctx, userID, isAdmin, action)
	}
	if returnFunc, ok := ret.Get(0).(func(context.Context, string, bool, accessservices.Action) accessservices.Decision); ok {
		r0 = returnFunc(ctx, userID, isAdmin, action)
	} else {
		r0 = ret.Get(0).(accessservices.Decision)
	}
	if returnFunc, ok := ret.Get(1).(func(context.Context, string, bool, accessservices.Action) error); ok {
		r1 = returnFunc(ctx, userID, isAdmin, action)
	} else {
		r1 = ret.Error(1)
	}
	return r0, r1
}

// MockPolicyDecider_Decide_Call is a *mock.Call that shadows Run/Return methods with type explicit version for method 'Decide'
type MockPolicyDecider_Decide_Call struct {
	*mock.Call
}

// Decide is a helper method to define mock.On call
//   - ctx context.Context
//   - userID string
//   - isAdmin bool
//   - action accessservices.Action
func (_e *MockPolicyDecider_Expecter) Decide(ctx any, userID any, isAdmin any, action any) *MockPolicyDecider_Decide_Call {
	return &MockPolicyDecider_Decide_Call{Call: _e.mock.On("Decide", ctx, userID, isAdmin, action)}
}

func (_c *MockPolicyDecider_Decide_Call) Run(run func(ctx context.Context, userID string, isAdmin bool, action accessservices.Action)) *MockPolicyDecider_Decide_Call {
	_c.Call.Run(func(args mock.Arguments) {
		var arg0 context.Context
		if args[0] != nil {
			arg0 = args[0].(context.Context)
		}
		var arg1 string
		if args[1] != nil {
			arg1 = args[1].(string)
		}
		var arg2 bool
		if args[2] != nil {
			arg2 = args[2].(bool)
		}
		var arg3 accessservices.Action
		if args[3] != nil {
			arg3 = args[3].(accessservices.Action)
		}
		run(
			arg0,
			arg1,
			arg2,
			arg3,
		)
	})
	return _c
}

func (_c *MockPolicyDecider_Decide_Call) Return(decision accessservices.Decision, err error) *MockPolicyDecider_Decide_Call {
	_c.Call.Return(decision, err)
	return _c
}

func (_c *MockPolicyDecider_Decide_Call) RunAndReturn(run func(ctx context.Context, userID string, isAdmin bool, action accessservices.Action) (accessservices.Decision, error)) *MockPolicyDecider_Decide_Call {
	_c.Call.Return(run)
	return _c
}

// Location provides a mock function for the type MockPolicyDecider
func (_mock *MockPolicyDecider) Location() *time.Location {
	ret := _mock.Called()

	if len(ret) == 0 {
		panic("no return value specified for Location")
	}

	var r0 *time.Location
	if returnFunc, ok := ret.Get(0).(func() *time.Location); ok {
		r0 = returnFunc()
	} else {
		if ret.Get(0) != nil {
			r0 = ret.Get(0).(*time.Location)
		}
	}
	return r0
}

// MockPolicyDecider_Location_Call is a *mock.Call that shadows Run/Return methods with type explicit version for method 'Location'
type MockPolicyDecider_Location_Call struct {
	*mock.Call
}

// Location is a helper method to define mock.On call
func (_e *MockPolicyDecider_Expecter) Location() *MockPolicyDecider_Location_Call {
	return &MockPolicyDecider_Location_Call{Call: _e.mock.On("Location")}
}

func (_c *MockPolicyDecider_Location_Call) Run(run func()) *MockPolicyDecider_Location_Call {
	_c.Call.Run(func(args mock.Arguments) {
		run()
	})
	return _c
}

func (_c *MockPolicyDecider_Location_Call) Return(location *time.Location) *MockPolicyDecider_Location_Call {
	_c.Call.Return(location)
	return _c
}

func (_c *MockPolicyDecider_Location_Call) RunAndReturn(run func() *time.Location) *MockPolicyDecider_Location_Call {
	_c.Call.Return(run)
	return _c
}

// Principal provides a mock function for the type MockPolicyDecider
func (_mock *MockPolicyDecider) Principal(ctx context.Context, userID string, isAdmin bool) (accessservices.Principal, error) {
	ret := _mock.Called(ctx, userID, isAdmin)

	if len(ret) == 0 {
		panic("no return value specified for Principal")
	}

	var r0 accessservices.Principal
	var r1 error
	if returnFunc, ok := ret.Get(0).(func(context.Context, string, bool) (accessservices.Principal, error)); ok {
		return returnFunc(ctx, userID, isAdmin)
	}
	if returnFunc, ok := ret.Get(0).(func(context.Context, string, bool) accessservices.Principal); ok {
		r0 = returnFunc(ctx, userID, isAdmin)
	} else {
		r0 = ret.Get(0).(accessservices.Principal)
	}
	if returnFunc, ok := ret.Get(1).(func(context.Context, string, bool) error); ok {
		r1 = returnFunc(ctx, userID, isAdmin)
	} else {
		r1 = ret.Error(1)
	}
	return r0, r1
}

// MockPolicyDecider_Principal_Call is a *mock.Call that shadows Run/Return methods with type explicit version for method 'Principal'
type MockPolicyDecider_Principal_Call struct {
	*mock.Call
}

// Principal is a helper method to define mock.On call
//   - ctx context.Context
//   - userID string
//   - isAdmin bool
func (_e *MockPolicyDecider_Expecter) Principal(ctx any, userID any, isAdmin any) *MockPolicyDecider_Principal_Call {
	return &MockPolicyDecider_Principal_Call{Call: _e.mock.On("Principal", ctx, userID, isAdmin)}
}

func (_c *MockPolicyDecider_Principal_Call) Run(run func(ctx context.Context, userID string, isAdmin bool)) *MockPolicyDecider_Principal_Call {
	_c.Call.Run(func(args mock.Arguments) {
		var arg0 context.Context
		if args[0] != nil {
			arg0 = args[0].(context.Context)
		}
		var arg1 string
		if args[1] != nil {
			arg1 = args[1].(string)
		}
		var arg2 bool
		if args[2] != nil {
			arg2 = args[2].(bool)
		}
		run(
			arg0,
			arg1,
			arg2,
		)
	})
	return _c
}

func (_c *MockPolicyDecider_Principal_Call) Return(principal accessservices.Principal, err error) *MockPolicyDecider_Principal_Call {
	_c.Call.Return(principal, err)
	return _c
}

func (_c *MockPolicyDecider_Principal_Call) RunAndReturn(run func(ctx context.Context, userID string, isAdmin bool) (accessservices.Principal, error)) *MockPolicyDecider_Principal_Call {
	_c.Call.Return(run)
	return _c
}

// CreditCost provides a mock function for the type MockPolicyDecider
func (_mock *MockPolicyDecider) CreditCost(action accessservices.Action) int {
	ret := _mock.Called(action)

	if len(ret) == 0 {
		panic("no return value specified for CreditCost")
	}

	var r0 int
	if returnFunc, ok := ret.Get(0).(func(accessservices.Action) int); ok {
		r0 = returnFunc(action)
	} else {
		r0 = ret.Get(0).(int)
	}
	return r0
}

// MockPolicyDecider_CreditCost_Call is a *mock.Call that shadows Run/Return methods with type explicit version for method 'CreditCost'
type MockPolicyDecider_CreditCost_Call struct {
	*mock.Call
}

// CreditCost is a helper method to define mock.On call
//   - action accessservices.Action
func (_e *MockPolicyDecider_Expecter) CreditCost(action any) *MockPolicyDecider_CreditCost_Call {
	return &MockPolicyDecider_CreditCost_Call{Call: _e.mock.On("CreditCost", action)}
}

func (_c *MockPolicyDecider_CreditCost_Call) Run(run func(action accessservices.Action)) *MockPolicyDecider_CreditCost_Call {
	_c.Call.Run(func(args mock.Arguments) {
		var arg0 accessservices.Action
		if args[0] != nil {
			arg0 = args[0].(accessservices.Action)
		}
		run(
			arg0,
		)
	})
	return _c
}

func (_c *MockPolicyDecider_CreditCost_Call) Return(creditCost int) *MockPolicyDecider_CreditCost_Call {
	_c.Call.Return(creditCost)
	return _c
}

func (_c *MockPolicyDecider_CreditCost_Call) RunAndReturn(run func(action accessservices.Action) int) *MockPolicyDecider_CreditCost_Call {
	_c.Call.Return(run)
	return _c
}

// NewMockUsageMeter creates a new instance of MockUsageMeter. It also registers a testing interface on the mock and a cleanup function to assert the mocks expectations.
// The first argument is typically a *testing.T value.
func NewMockUsageMeter(t interface {
	mock.TestingT
	Cleanup(func())
}) *MockUsageMeter {
	if helper, ok := t.(interface{ Helper() }); ok {
		helper.Helper()
	}

	mock := &MockUsageMeter{}
	mock.Mock.Test(t)

	t.Cleanup(func() {
		if helper, ok := t.(interface{ Helper() }); ok {
			helper.Helper()
		}
		mock.AssertExpectations(t)
	})

	return mock
}

// MockUsageMeter is a hand-maintained mock type for the UsageMeter type
type MockUsageMeter struct {
	mock.Mock
}

type MockUsageMeter_Expecter struct {
	mock *mock.Mock
}

func (_m *MockUsageMeter) EXPECT() *MockUsageMeter_Expecter {
	return &MockUsageMeter_Expecter{mock: &_m.Mock}
}

// Commit provides a mock function for the type MockUsageMeter
func (_mock *MockUsageMeter) Commit(ctx context.Context, reservationID string) error {
	ret := _mock.Called(ctx, reservationID)

	if len(ret) == 0 {
		panic("no return value specified for Commit")
	}

	var r0 error
	if returnFunc, ok := ret.Get(0).(func(context.Context, string) error); ok {
		r0 = returnFunc(ctx, reservationID)
	} else {
		r0 = ret.Error(0)
	}
	return r0
}

// MockUsageMeter_Commit_Call is a *mock.Call that shadows Run/Return methods with type explicit version for method 'Commit'
type MockUsageMeter_Commit_Call struct {
	*mock.Call
}

// Commit is a helper method to define mock.On call
//   - ctx context.Context
//   - reservationID string
func (_e *MockUsageMeter_Expecter) Commit(ctx any, reservationID any) *MockUsageMeter_Commit_Call {
	return &MockUsageMeter_Commit_Call{Call: _e.mock.On("Commit", ctx, reservationID)}
}

func (_c *MockUsageMeter_Commit_Call) Run(run func(ctx context.Context, reservationID string)) *MockUsageMeter_Commit_Call {
	_c.Call.Run(func(args mock.Arguments) {
		var arg0 context.Context
		if args[0] != nil {
			arg0 = args[0].(context.Context)
		}
		var arg1 string
		if args[1] != nil {
			arg1 = args[1].(string)
		}
		run(
			arg0,
			arg1,
		)
	})
	return _c
}

func (_c *MockUsageMeter_Commit_Call) Return(err error) *MockUsageMeter_Commit_Call {
	_c.Call.Return(err)
	return _c
}

func (_c *MockUsageMeter_Commit_Call) RunAndReturn(run func(ctx context.Context, reservationID string) error) *MockUsageMeter_Commit_Call {
	_c.Call.Return(run)
	return _c
}

// CommitByBaseTx provides a mock function for the type MockUsageMeter
func (_mock *MockUsageMeter) CommitByBaseTx(ctx context.Context, tx *gorm.DB, userID, idempotencyBase string) (int, error) {
	ret := _mock.Called(ctx, tx, userID, idempotencyBase)

	if len(ret) == 0 {
		panic("no return value specified for CommitByBaseTx")
	}

	var r0 int
	var r1 error
	if returnFunc, ok := ret.Get(0).(func(context.Context, *gorm.DB, string, string) (int, error)); ok {
		return returnFunc(ctx, tx, userID, idempotencyBase)
	}
	if returnFunc, ok := ret.Get(0).(func(context.Context, *gorm.DB, string, string) int); ok {
		r0 = returnFunc(ctx, tx, userID, idempotencyBase)
	} else if ret.Get(0) != nil {
		r0 = ret.Get(0).(int)
	}
	if returnFunc, ok := ret.Get(1).(func(context.Context, *gorm.DB, string, string) error); ok {
		r1 = returnFunc(ctx, tx, userID, idempotencyBase)
	} else {
		r1 = ret.Error(1)
	}
	return r0, r1
}

// MockUsageMeter_CommitByBaseTx_Call is a *mock.Call that shadows Run/Return methods with type explicit version for method 'CommitByBaseTx'
type MockUsageMeter_CommitByBaseTx_Call struct {
	*mock.Call
}

// CommitByBaseTx is a helper method to define mock.On call
func (_e *MockUsageMeter_Expecter) CommitByBaseTx(ctx any, tx any, userID any, idempotencyBase any) *MockUsageMeter_CommitByBaseTx_Call {
	return &MockUsageMeter_CommitByBaseTx_Call{Call: _e.mock.On("CommitByBaseTx", ctx, tx, userID, idempotencyBase)}
}

func (_c *MockUsageMeter_CommitByBaseTx_Call) Run(run func(ctx context.Context, tx *gorm.DB, userID string, idempotencyBase string)) *MockUsageMeter_CommitByBaseTx_Call {
	_c.Call.Run(func(args mock.Arguments) {
		var arg0 context.Context
		if args[0] != nil {
			arg0 = args[0].(context.Context)
		}
		var arg1 *gorm.DB
		if args[1] != nil {
			arg1 = args[1].(*gorm.DB)
		}
		var arg2 string
		if args[2] != nil {
			arg2 = args[2].(string)
		}
		var arg3 string
		if args[3] != nil {
			arg3 = args[3].(string)
		}
		run(arg0, arg1, arg2, arg3)
	})
	return _c
}

func (_c *MockUsageMeter_CommitByBaseTx_Call) Return(count int, err error) *MockUsageMeter_CommitByBaseTx_Call {
	_c.Call.Return(count, err)
	return _c
}

func (_c *MockUsageMeter_CommitByBaseTx_Call) RunAndReturn(run func(ctx context.Context, tx *gorm.DB, userID string, idempotencyBase string) (int, error)) *MockUsageMeter_CommitByBaseTx_Call {
	_c.Call.Return(run)
	return _c
}

// ReleaseByBaseTx provides a mock function for the type MockUsageMeter
func (_mock *MockUsageMeter) ReleaseByBaseTx(ctx context.Context, tx *gorm.DB, userID, idempotencyBase string) error {
	ret := _mock.Called(ctx, tx, userID, idempotencyBase)

	if len(ret) == 0 {
		panic("no return value specified for ReleaseByBaseTx")
	}

	var r0 error
	if returnFunc, ok := ret.Get(0).(func(context.Context, *gorm.DB, string, string) error); ok {
		r0 = returnFunc(ctx, tx, userID, idempotencyBase)
	} else {
		r0 = ret.Error(0)
	}
	return r0
}

// MockUsageMeter_ReleaseByBaseTx_Call is a *mock.Call that shadows Run/Return methods with type explicit version for method 'ReleaseByBaseTx'
type MockUsageMeter_ReleaseByBaseTx_Call struct {
	*mock.Call
}

// ReleaseByBaseTx is a helper method to define mock.On call
func (_e *MockUsageMeter_Expecter) ReleaseByBaseTx(ctx any, tx any, userID any, idempotencyBase any) *MockUsageMeter_ReleaseByBaseTx_Call {
	return &MockUsageMeter_ReleaseByBaseTx_Call{Call: _e.mock.On("ReleaseByBaseTx", ctx, tx, userID, idempotencyBase)}
}

func (_c *MockUsageMeter_ReleaseByBaseTx_Call) Run(run func(ctx context.Context, tx *gorm.DB, userID string, idempotencyBase string)) *MockUsageMeter_ReleaseByBaseTx_Call {
	_c.Call.Run(func(args mock.Arguments) {
		var arg0 context.Context
		if args[0] != nil {
			arg0 = args[0].(context.Context)
		}
		var arg1 *gorm.DB
		if args[1] != nil {
			arg1 = args[1].(*gorm.DB)
		}
		var arg2 string
		if args[2] != nil {
			arg2 = args[2].(string)
		}
		var arg3 string
		if args[3] != nil {
			arg3 = args[3].(string)
		}
		run(arg0, arg1, arg2, arg3)
	})
	return _c
}

func (_c *MockUsageMeter_ReleaseByBaseTx_Call) Return(err error) *MockUsageMeter_ReleaseByBaseTx_Call {
	_c.Call.Return(err)
	return _c
}

func (_c *MockUsageMeter_ReleaseByBaseTx_Call) RunAndReturn(run func(ctx context.Context, tx *gorm.DB, userID string, idempotencyBase string) error) *MockUsageMeter_ReleaseByBaseTx_Call {
	_c.Call.Return(run)
	return _c
}

// ReleaseByBase provides a mock function for the type MockUsageMeter
func (_mock *MockUsageMeter) ReleaseByBase(ctx context.Context, userID, idempotencyBase string) error {
	ret := _mock.Called(ctx, userID, idempotencyBase)

	if len(ret) == 0 {
		panic("no return value specified for ReleaseByBase")
	}

	var r0 error
	if returnFunc, ok := ret.Get(0).(func(context.Context, string, string) error); ok {
		r0 = returnFunc(ctx, userID, idempotencyBase)
	} else {
		r0 = ret.Error(0)
	}
	return r0
}

// MockUsageMeter_ReleaseByBase_Call is a *mock.Call that shadows Run/Return methods with type explicit version for method 'ReleaseByBase'
type MockUsageMeter_ReleaseByBase_Call struct {
	*mock.Call
}

// ReleaseByBase is a helper method to define mock.On call
func (_e *MockUsageMeter_Expecter) ReleaseByBase(ctx any, userID any, idempotencyBase any) *MockUsageMeter_ReleaseByBase_Call {
	return &MockUsageMeter_ReleaseByBase_Call{Call: _e.mock.On("ReleaseByBase", ctx, userID, idempotencyBase)}
}

func (_c *MockUsageMeter_ReleaseByBase_Call) Run(run func(ctx context.Context, userID string, idempotencyBase string)) *MockUsageMeter_ReleaseByBase_Call {
	_c.Call.Run(func(args mock.Arguments) {
		var arg0 context.Context
		if args[0] != nil {
			arg0 = args[0].(context.Context)
		}
		var arg1 string
		if args[1] != nil {
			arg1 = args[1].(string)
		}
		var arg2 string
		if args[2] != nil {
			arg2 = args[2].(string)
		}
		run(arg0, arg1, arg2)
	})
	return _c
}

func (_c *MockUsageMeter_ReleaseByBase_Call) Return(err error) *MockUsageMeter_ReleaseByBase_Call {
	_c.Call.Return(err)
	return _c
}

func (_c *MockUsageMeter_ReleaseByBase_Call) RunAndReturn(run func(ctx context.Context, userID string, idempotencyBase string) error) *MockUsageMeter_ReleaseByBase_Call {
	_c.Call.Return(run)
	return _c
}

// Release provides a mock function for the type MockUsageMeter
func (_mock *MockUsageMeter) Release(ctx context.Context, reservationID string) error {
	ret := _mock.Called(ctx, reservationID)

	if len(ret) == 0 {
		panic("no return value specified for Release")
	}

	var r0 error
	if returnFunc, ok := ret.Get(0).(func(context.Context, string) error); ok {
		r0 = returnFunc(ctx, reservationID)
	} else {
		r0 = ret.Error(0)
	}
	return r0
}

// MockUsageMeter_Release_Call is a *mock.Call that shadows Run/Return methods with type explicit version for method 'Release'
type MockUsageMeter_Release_Call struct {
	*mock.Call
}

// Release is a helper method to define mock.On call
//   - ctx context.Context
//   - reservationID string
func (_e *MockUsageMeter_Expecter) Release(ctx any, reservationID any) *MockUsageMeter_Release_Call {
	return &MockUsageMeter_Release_Call{Call: _e.mock.On("Release", ctx, reservationID)}
}

func (_c *MockUsageMeter_Release_Call) Run(run func(ctx context.Context, reservationID string)) *MockUsageMeter_Release_Call {
	_c.Call.Run(func(args mock.Arguments) {
		var arg0 context.Context
		if args[0] != nil {
			arg0 = args[0].(context.Context)
		}
		var arg1 string
		if args[1] != nil {
			arg1 = args[1].(string)
		}
		run(
			arg0,
			arg1,
		)
	})
	return _c
}

func (_c *MockUsageMeter_Release_Call) Return(err error) *MockUsageMeter_Release_Call {
	_c.Call.Return(err)
	return _c
}

func (_c *MockUsageMeter_Release_Call) RunAndReturn(run func(ctx context.Context, reservationID string) error) *MockUsageMeter_Release_Call {
	_c.Call.Return(run)
	return _c
}

// Reserve provides a mock function for the type MockUsageMeter
func (_mock *MockUsageMeter) Reserve(ctx context.Context, userID string, plan enums.PlanKey, action accessservices.Action, charges []accessservices.Charge, idempotencyBase string, refType enums.UsageRefType, refID string, lease time.Duration, now time.Time, loc *time.Location) (*accessservices.Reservation, error) {
	ret := _mock.Called(ctx, userID, plan, action, charges, idempotencyBase, refType, refID, lease, now, loc)

	if len(ret) == 0 {
		panic("no return value specified for Reserve")
	}

	var r0 *accessservices.Reservation
	var r1 error
	if returnFunc, ok := ret.Get(0).(func(context.Context, string, enums.PlanKey, accessservices.Action, []accessservices.Charge, string, enums.UsageRefType, string, time.Duration, time.Time, *time.Location) (*accessservices.Reservation, error)); ok {
		return returnFunc(ctx, userID, plan, action, charges, idempotencyBase, refType, refID, lease, now, loc)
	}
	if returnFunc, ok := ret.Get(0).(func(context.Context, string, enums.PlanKey, accessservices.Action, []accessservices.Charge, string, enums.UsageRefType, string, time.Duration, time.Time, *time.Location) *accessservices.Reservation); ok {
		r0 = returnFunc(ctx, userID, plan, action, charges, idempotencyBase, refType, refID, lease, now, loc)
	} else {
		if ret.Get(0) != nil {
			r0 = ret.Get(0).(*accessservices.Reservation)
		}
	}
	if returnFunc, ok := ret.Get(1).(func(context.Context, string, enums.PlanKey, accessservices.Action, []accessservices.Charge, string, enums.UsageRefType, string, time.Duration, time.Time, *time.Location) error); ok {
		r1 = returnFunc(ctx, userID, plan, action, charges, idempotencyBase, refType, refID, lease, now, loc)
	} else {
		r1 = ret.Error(1)
	}
	return r0, r1
}

// MockUsageMeter_Reserve_Call is a *mock.Call that shadows Run/Return methods with type explicit version for method 'Reserve'
type MockUsageMeter_Reserve_Call struct {
	*mock.Call
}

// Reserve is a helper method to define mock.On call
//   - ctx context.Context
//   - userID string
//   - plan enums.PlanKey
//   - action accessservices.Action
//   - charges []accessservices.Charge
//   - idempotencyBase string
//   - refType enums.UsageRefType
//   - refID string
//   - lease time.Duration
//   - now time.Time
//   - loc *time.Location
func (_e *MockUsageMeter_Expecter) Reserve(ctx any, userID any, plan any, action any, charges any, idempotencyBase any, refType any, refID any, lease any, now any, loc any) *MockUsageMeter_Reserve_Call {
	return &MockUsageMeter_Reserve_Call{Call: _e.mock.On("Reserve", ctx, userID, plan, action, charges, idempotencyBase, refType, refID, lease, now, loc)}
}

func (_c *MockUsageMeter_Reserve_Call) Run(run func(ctx context.Context, userID string, plan enums.PlanKey, action accessservices.Action, charges []accessservices.Charge, idempotencyBase string, refType enums.UsageRefType, refID string, lease time.Duration, now time.Time, loc *time.Location)) *MockUsageMeter_Reserve_Call {
	_c.Call.Run(func(args mock.Arguments) {
		var arg0 context.Context
		if args[0] != nil {
			arg0 = args[0].(context.Context)
		}
		var arg1 string
		if args[1] != nil {
			arg1 = args[1].(string)
		}
		var arg2 enums.PlanKey
		if args[2] != nil {
			arg2 = args[2].(enums.PlanKey)
		}
		var arg3 accessservices.Action
		if args[3] != nil {
			arg3 = args[3].(accessservices.Action)
		}
		var arg4 []accessservices.Charge
		if args[4] != nil {
			arg4 = args[4].([]accessservices.Charge)
		}
		var arg5 string
		if args[5] != nil {
			arg5 = args[5].(string)
		}
		var arg6 enums.UsageRefType
		if args[6] != nil {
			arg6 = args[6].(enums.UsageRefType)
		}
		var arg7 string
		if args[7] != nil {
			arg7 = args[7].(string)
		}
		var arg8 time.Duration
		if args[8] != nil {
			arg8 = args[8].(time.Duration)
		}
		var arg9 time.Time
		if args[9] != nil {
			arg9 = args[9].(time.Time)
		}
		var arg10 *time.Location
		if args[10] != nil {
			arg10 = args[10].(*time.Location)
		}
		run(
			arg0,
			arg1,
			arg2,
			arg3,
			arg4,
			arg5,
			arg6,
			arg7,
			arg8,
			arg9,
			arg10,
		)
	})
	return _c
}

func (_c *MockUsageMeter_Reserve_Call) Return(reservation *accessservices.Reservation, err error) *MockUsageMeter_Reserve_Call {
	_c.Call.Return(reservation, err)
	return _c
}

func (_c *MockUsageMeter_Reserve_Call) RunAndReturn(run func(ctx context.Context, userID string, plan enums.PlanKey, action accessservices.Action, charges []accessservices.Charge, idempotencyBase string, refType enums.UsageRefType, refID string, lease time.Duration, now time.Time, loc *time.Location) (*accessservices.Reservation, error)) *MockUsageMeter_Reserve_Call {
	_c.Call.Return(run)
	return _c
}

// CommitTx provides a mock function for the type MockUsageMeter
func (_mock *MockUsageMeter) CommitTx(ctx context.Context, tx *gorm.DB, reservationID string) error {
	ret := _mock.Called(ctx, tx, reservationID)

	if len(ret) == 0 {
		panic("no return value specified for CommitTx")
	}

	var r0 error
	if returnFunc, ok := ret.Get(0).(func(context.Context, *gorm.DB, string) error); ok {
		r0 = returnFunc(ctx, tx, reservationID)
	} else {
		r0 = ret.Error(0)
	}
	return r0
}

// MockUsageMeter_CommitTx_Call is a *mock.Call that shadows Run/Return methods with type explicit version for method 'CommitTx'
type MockUsageMeter_CommitTx_Call struct {
	*mock.Call
}

// CommitTx is a helper method to define mock.On call
//   - ctx context.Context
//   - tx *gorm.DB
//   - reservationID string
func (_e *MockUsageMeter_Expecter) CommitTx(ctx any, tx any, reservationID any) *MockUsageMeter_CommitTx_Call {
	return &MockUsageMeter_CommitTx_Call{Call: _e.mock.On("CommitTx", ctx, tx, reservationID)}
}

func (_c *MockUsageMeter_CommitTx_Call) Run(run func(ctx context.Context, tx *gorm.DB, reservationID string)) *MockUsageMeter_CommitTx_Call {
	_c.Call.Run(func(args mock.Arguments) {
		var arg0 context.Context
		if args[0] != nil {
			arg0 = args[0].(context.Context)
		}
		var arg1 *gorm.DB
		if args[1] != nil {
			arg1 = args[1].(*gorm.DB)
		}
		var arg2 string
		if args[2] != nil {
			arg2 = args[2].(string)
		}
		run(
			arg0,
			arg1,
			arg2,
		)
	})
	return _c
}

func (_c *MockUsageMeter_CommitTx_Call) Return(err error) *MockUsageMeter_CommitTx_Call {
	_c.Call.Return(err)
	return _c
}

func (_c *MockUsageMeter_CommitTx_Call) RunAndReturn(run func(ctx context.Context, tx *gorm.DB, reservationID string) error) *MockUsageMeter_CommitTx_Call {
	_c.Call.Return(run)
	return _c
}

// NewMockCreditRefunder creates a new instance of MockCreditRefunder. It also registers a testing interface on the mock and a cleanup function to assert the mocks expectations.
// The first argument is typically a *testing.T value.
func NewMockCreditRefunder(t interface {
	mock.TestingT
	Cleanup(func())
}) *MockCreditRefunder {
	if helper, ok := t.(interface{ Helper() }); ok {
		helper.Helper()
	}

	mock := &MockCreditRefunder{}
	mock.Mock.Test(t)

	t.Cleanup(func() {
		if helper, ok := t.(interface{ Helper() }); ok {
			helper.Helper()
		}
		mock.AssertExpectations(t)
	})

	return mock
}

// MockCreditRefunder is a hand-maintained mock type for the CreditRefunder type
type MockCreditRefunder struct {
	mock.Mock
}

type MockCreditRefunder_Expecter struct {
	mock *mock.Mock
}

func (_m *MockCreditRefunder) EXPECT() *MockCreditRefunder_Expecter {
	return &MockCreditRefunder_Expecter{mock: &_m.Mock}
}

// Refund provides a mock function for the type MockCreditRefunder
func (_mock *MockCreditRefunder) Refund(ctx context.Context, in accessservices.RefundInput) (int, error) {
	ret := _mock.Called(ctx, in)

	if len(ret) == 0 {
		panic("no return value specified for Refund")
	}

	var r0 int
	var r1 error
	if returnFunc, ok := ret.Get(0).(func(context.Context, accessservices.RefundInput) (int, error)); ok {
		return returnFunc(ctx, in)
	}
	if returnFunc, ok := ret.Get(0).(func(context.Context, accessservices.RefundInput) int); ok {
		r0 = returnFunc(ctx, in)
	} else if ret.Get(0) != nil {
		r0 = ret.Get(0).(int)
	}
	if returnFunc, ok := ret.Get(1).(func(context.Context, accessservices.RefundInput) error); ok {
		r1 = returnFunc(ctx, in)
	} else {
		r1 = ret.Error(1)
	}
	return r0, r1
}

// MockCreditRefunder_Refund_Call is a *mock.Call that shadows Run/Return methods with type explicit version for method 'Refund'
type MockCreditRefunder_Refund_Call struct {
	*mock.Call
}

// Refund is a helper method to define mock.On call
//   - ctx context.Context
//   - in accessservices.RefundInput
func (_e *MockCreditRefunder_Expecter) Refund(ctx any, in any) *MockCreditRefunder_Refund_Call {
	return &MockCreditRefunder_Refund_Call{Call: _e.mock.On("Refund", ctx, in)}
}

func (_c *MockCreditRefunder_Refund_Call) Run(run func(ctx context.Context, in accessservices.RefundInput)) *MockCreditRefunder_Refund_Call {
	_c.Call.Run(func(args mock.Arguments) {
		var arg0 context.Context
		if args[0] != nil {
			arg0 = args[0].(context.Context)
		}
		var arg1 accessservices.RefundInput
		if args[1] != nil {
			arg1 = args[1].(accessservices.RefundInput)
		}
		run(arg0, arg1)
	})
	return _c
}

func (_c *MockCreditRefunder_Refund_Call) Return(count int, err error) *MockCreditRefunder_Refund_Call {
	_c.Call.Return(count, err)
	return _c
}

func (_c *MockCreditRefunder_Refund_Call) RunAndReturn(run func(ctx context.Context, in accessservices.RefundInput) (int, error)) *MockCreditRefunder_Refund_Call {
	_c.Call.Return(run)
	return _c
}

// RefundTx provides a mock function for the type MockCreditRefunder
func (_mock *MockCreditRefunder) RefundTx(ctx context.Context, tx *gorm.DB, in accessservices.RefundInput) (int, error) {
	ret := _mock.Called(ctx, tx, in)

	if len(ret) == 0 {
		panic("no return value specified for RefundTx")
	}

	var r0 int
	var r1 error
	if returnFunc, ok := ret.Get(0).(func(context.Context, *gorm.DB, accessservices.RefundInput) (int, error)); ok {
		return returnFunc(ctx, tx, in)
	}
	if returnFunc, ok := ret.Get(0).(func(context.Context, *gorm.DB, accessservices.RefundInput) int); ok {
		r0 = returnFunc(ctx, tx, in)
	} else if ret.Get(0) != nil {
		r0 = ret.Get(0).(int)
	}
	if returnFunc, ok := ret.Get(1).(func(context.Context, *gorm.DB, accessservices.RefundInput) error); ok {
		r1 = returnFunc(ctx, tx, in)
	} else {
		r1 = ret.Error(1)
	}
	return r0, r1
}

// MockCreditRefunder_RefundTx_Call is a *mock.Call that shadows Run/Return methods with type explicit version for method 'RefundTx'
type MockCreditRefunder_RefundTx_Call struct {
	*mock.Call
}

// RefundTx is a helper method to define mock.On call
//   - ctx context.Context
//   - tx *gorm.DB
//   - in accessservices.RefundInput
func (_e *MockCreditRefunder_Expecter) RefundTx(ctx any, tx any, in any) *MockCreditRefunder_RefundTx_Call {
	return &MockCreditRefunder_RefundTx_Call{Call: _e.mock.On("RefundTx", ctx, tx, in)}
}

func (_c *MockCreditRefunder_RefundTx_Call) Run(run func(ctx context.Context, tx *gorm.DB, in accessservices.RefundInput)) *MockCreditRefunder_RefundTx_Call {
	_c.Call.Run(func(args mock.Arguments) {
		var arg0 context.Context
		if args[0] != nil {
			arg0 = args[0].(context.Context)
		}
		var arg1 *gorm.DB
		if args[1] != nil {
			arg1 = args[1].(*gorm.DB)
		}
		var arg2 accessservices.RefundInput
		if args[2] != nil {
			arg2 = args[2].(accessservices.RefundInput)
		}
		run(arg0, arg1, arg2)
	})
	return _c
}

func (_c *MockCreditRefunder_RefundTx_Call) Return(count int, err error) *MockCreditRefunder_RefundTx_Call {
	_c.Call.Return(count, err)
	return _c
}

func (_c *MockCreditRefunder_RefundTx_Call) RunAndReturn(run func(ctx context.Context, tx *gorm.DB, in accessservices.RefundInput) (int, error)) *MockCreditRefunder_RefundTx_Call {
	_c.Call.Return(run)
	return _c
}
